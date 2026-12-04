package core

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"
)

// Subscribers per country for the statistics dashboard (LST-99).
//
// The count reads every subscriber (900,000 in production), so it is not made on every request:
// the answer of a scope (all subscribers = key 0, or one list) is kept in memory for countriesTTL,
// a failure for countriesErrTTL, and only one count runs at a time in the whole process, so the
// card can never take more than one database connection. Requests for a scope that is being
// counted wait for that count instead of starting another.

var (
	// ErrCountriesBusy: another count held the only slot for longer than the wait. Nothing was
	// counted, so it is not remembered.
	ErrCountriesBusy = errors.New("another country count is running")

	countriesTTL        = 10 * time.Minute
	countriesErrTTL     = time.Minute
	countriesSlotWait   = 20 * time.Second
	countriesQueryLimit = 20 * time.Second
)

type countryCompute func(ctx context.Context, key int, dynamic bool) (models.CountryCounts, error)

type countryEntry struct {
	out models.CountryCounts
	err error
	at  time.Time
}

type countryCall struct {
	done chan struct{}
	out  models.CountryCounts
	err  error
}

// countryCache is the cache, the single-flight and the slot. mu is never held while waiting for
// a count or while counting.
type countryCache struct {
	mu       sync.Mutex
	cache    map[int]countryEntry
	inflight map[int]*countryCall
	slot     chan struct{}

	now       func() time.Time
	compute   countryCompute
	slotWait  time.Duration
	ttlOK     time.Duration
	ttlErr    time.Duration
	queryTime time.Duration
}

func newCountryCache(compute countryCompute) *countryCache {
	return &countryCache{
		cache:     map[int]countryEntry{},
		inflight:  map[int]*countryCall{},
		slot:      make(chan struct{}, 1),
		now:       time.Now,
		compute:   compute,
		slotWait:  countriesSlotWait,
		ttlOK:     countriesTTL,
		ttlErr:    countriesErrTTL,
		queryTime: countriesQueryLimit,
	}
}

// get returns the answer for key (0 = all subscribers). A caller that gives up (ctx) leaves the
// count running for the others.
func (c *countryCache) get(ctx context.Context, key int, dynamic bool) (models.CountryCounts, error) {
	c.mu.Lock()
	if e, ok := c.cache[key]; ok {
		ttl := c.ttlOK
		if e.err != nil {
			ttl = c.ttlErr
		}
		if c.now().Sub(e.at) < ttl {
			c.mu.Unlock()
			return e.out, e.err
		}
	}
	call := c.inflight[key]
	if call == nil {
		call = &countryCall{done: make(chan struct{})}
		c.inflight[key] = call
		go c.run(call, key, dynamic)
	}
	c.mu.Unlock() // before waiting: the count takes mu to store its answer

	select {
	case <-call.done:
		return call.out, call.err
	case <-ctx.Done():
		return models.CountryCounts{}, ctx.Err()
	}
}

// run takes the only slot, counts and stores the answer. The count does not belong to the request
// that started it, so it has its own time limit.
func (c *countryCache) run(call *countryCall, key int, dynamic bool) {
	var (
		out models.CountryCounts
		err error
	)
	select {
	case c.slot <- struct{}{}:
		ctx, cancel := context.WithTimeout(context.Background(), c.queryTime)
		out, err = c.compute(ctx, key, dynamic)
		cancel()
		<-c.slot
	case <-time.After(c.slotWait):
		err = ErrCountriesBusy
	}

	c.mu.Lock()
	call.out, call.err = out, err
	// A reset or a forget while the count ran removed the call: the answer may be older than the
	// change, so it is given to those who waited for it and not kept.
	if c.inflight[key] == call {
		delete(c.inflight, key)
		if err == nil || !errors.Is(err, ErrCountriesBusy) {
			c.cache[key] = countryEntry{out: out, err: err, at: c.now()}
		}
	}
	c.mu.Unlock()
	close(call.done)
}

// reset forgets every answer and every count in progress.
func (c *countryCache) reset() {
	c.mu.Lock()
	c.cache = map[int]countryEntry{}
	c.inflight = map[int]*countryCall{}
	c.mu.Unlock()
}

// forget forgets the answer and the count in progress of one scope.
func (c *countryCache) forget(key int) {
	c.mu.Lock()
	delete(c.cache, key)
	delete(c.inflight, key)
	c.mu.Unlock()
}

// CountryCounts returns the subscribers per country of all subscribers (listID 0) or of one list.
// The caller has checked that the list exists and that the user may count it, and says whether
// it is a dynamic list.
func (c *Core) CountryCounts(ctx context.Context, listID int, dynamic bool) (models.CountryCounts, error) {
	return c.countries.get(ctx, listID, dynamic)
}

// ResetCountryCounts forgets every kept answer (after an import).
func (c *Core) ResetCountryCounts() { c.countries.reset() }

// ForgetCountryCounts forgets the kept answer of one list (deleted, trashed, restored).
func (c *Core) ForgetCountryCounts(listID int) { c.countries.forget(listID) }

// CountryListHead returns the list as the card names it. It is read on every request.
func (c *Core) CountryListHead(id int) (models.CountryList, error) {
	var out models.CountryList
	if err := c.q.AxmSubscriberCountriesListHead.Get(&out, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return out, ErrNotFound
		}
		c.log.Printf("error reading a list for the country counts: %v", err)
		return out, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
	}
	return out, nil
}

// CountryListChoices returns the lists the scope selector offers: all of them, or those of ids.
func (c *Core) CountryListChoices(all bool, ids []int) ([]models.CountryList, error) {
	out := []models.CountryList{}
	if err := c.q.AxmSubscriberCountriesChoices.Select(&out, all, pq.Array(ids)); err != nil {
		c.log.Printf("error reading the lists of the country counts: %v", err)
		return nil, echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("stats.errorReading"))
	}
	return out, nil
}

// countCountries is the real count: one read-only transaction on one connection with a time limit
// on the server side too.
func (c *Core) countCountries(ctx context.Context, key int, dynamic bool) (models.CountryCounts, error) {
	var out models.CountryCounts
	tx, err := c.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SET LOCAL statement_timeout = '20s'"); err != nil {
		return out, err
	}
	// No parallel workers: the count then takes one process of the database instead of three, which
	// is what the dashboard's own queries compete with. On the 900,000-row synthetic database it
	// costs nothing (0.7 s against 0.5 s with workers) and cut the slowdown of /api/dashboard/counts
	// under constant counting from +391 ms (p95) to +133 ms (LST-99 load test).
	if _, err := tx.ExecContext(ctx, "SET LOCAL max_parallel_workers_per_gather = 0"); err != nil {
		return out, err
	}

	var (
		rows  []countryRaw
		basis = models.CountryBasisSubscriptions
	)
	switch {
	case key == 0:
		basis = models.CountryBasisSubscribers
		err = tx.Stmtx(c.q.AxmSubscriberCountriesAll).SelectContext(ctx, &rows)
	case dynamic:
		basis = models.CountryBasisDynamic
		err = tx.Stmtx(c.q.AxmSubscriberCountriesDynamic).SelectContext(ctx, &rows, key)
	default:
		err = tx.Stmtx(c.q.AxmSubscriberCountriesList).SelectContext(ctx, &rows, key)
	}
	if err != nil {
		return out, err
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	out = buildCountryCounts(rows, basis, c.countries.now())
	out.ListID = key
	return out, nil
}

// countryRaw is a row of the count queries: country key, status and number.
type countryRaw struct {
	Country string `db:"country"`
	Status  string `db:"status"`
	Count   int    `db:"count"`
}

// statusColumns are the statuses a scope shows, in the order of the card; all are in every answer.
var statusColumns = map[string][]string{
	models.CountryBasisSubscribers:   {"enabled", "disabled", "blocklisted"},
	models.CountryBasisSubscriptions: {"confirmed", "unconfirmed", "unsubscribed"},
	models.CountryBasisDynamic:       {},
}

// buildCountryCounts folds the rows into countries: codes by size (then by code), then the values that
// are not a code, then the subscribers without a value. A scope with nobody has no rows at all.
func buildCountryCounts(raw []countryRaw, basis string, at time.Time) models.CountryCounts {
	cols := statusColumns[basis]
	newRow := func(key string) *models.CountryRow {
		r := &models.CountryRow{Key: key, ByStatus: map[string]int{}}
		for _, s := range cols {
			r.ByStatus[s] = 0
		}
		return r
	}
	out := models.CountryCounts{Basis: basis, ComputedAt: at, ByStatus: newRow("").ByStatus, Rows: []models.CountryRow{}}
	byKey := map[string]*models.CountryRow{}
	for _, x := range raw {
		r := byKey[x.Country]
		if r == nil {
			r = newRow(x.Country)
			byKey[x.Country] = r
		}
		r.Total += x.Count
		out.Total += x.Count
		if len(cols) > 0 {
			r.ByStatus[x.Status] += x.Count
			out.ByStatus[x.Status] += x.Count
		}
	}
	rank := func(key string) int {
		switch key {
		case models.CountryUnspecified:
			return 2
		case models.CountryInvalid:
			return 1
		}
		return 0
	}
	for _, r := range byKey {
		out.Rows = append(out.Rows, *r)
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if ra, rb := rank(a.Key), rank(b.Key); ra != rb {
			return ra < rb
		}
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.Key < b.Key
	})
	return out
}
