package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/knadh/listmonk/models"
)

// A fake clock and a fake count: the cache is tested without a database. Run them with the race
// detector when the cache changes: go test -race ./internal/core -run Countr (CI does not do it).

type fakeCountries struct {
	cache *countryCache
	mu    sync.Mutex
	clock time.Time
	calls map[int]int
	// running is how many counts are in progress now, peak the most there were at once.
	running, peak int32
	gate          map[int]chan struct{} // a key with a gate waits for it before it answers
	started       chan int              // a key is sent when its count starts (buffered)
	fail          map[int]error
	version       int // what the next answers say, to tell an old answer from a new one
}

func newFakeCountries() *fakeCountries {
	f := &fakeCountries{
		clock:   time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC),
		calls:   map[int]int{},
		gate:    map[int]chan struct{}{},
		started: make(chan int, 100),
		fail:    map[int]error{},
	}
	f.cache = newCountryCache(f.compute)
	f.cache.now = func() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.clock }
	f.cache.slotWait = 50 * time.Millisecond
	return f
}

func (f *fakeCountries) compute(ctx context.Context, key int, dynamic bool) (models.CountryCounts, error) {
	n := atomic.AddInt32(&f.running, 1)
	defer atomic.AddInt32(&f.running, -1)
	for {
		p := atomic.LoadInt32(&f.peak)
		if n <= p || atomic.CompareAndSwapInt32(&f.peak, p, n) {
			break
		}
	}
	f.mu.Lock()
	f.calls[key]++
	g, err, v := f.gate[key], f.fail[key], f.version
	f.mu.Unlock()
	f.started <- key
	if g != nil {
		<-g
	}
	if err != nil {
		return models.CountryCounts{}, err
	}
	return models.CountryCounts{ListID: key, Total: v}, nil
}

func (f *fakeCountries) count(key int) int { f.mu.Lock(); defer f.mu.Unlock(); return f.calls[key] }
func (f *fakeCountries) advance(d time.Duration) {
	f.mu.Lock()
	f.clock = f.clock.Add(d)
	f.mu.Unlock()
}

func within(t *testing.T, d time.Duration, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { fn(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatal("did not finish in time (a deadlock?)")
	}
}

func (f *fakeCountries) get(key int) (models.CountryCounts, error) {
	return f.cache.get(context.Background(), key, false)
}

// Twenty requests for one scope that is being counted: one count, one answer, no deadlock.
func TestCountriesSameKeyOneCount(t *testing.T) {
	f := newFakeCountries()
	f.gate[0] = make(chan struct{})
	var wg sync.WaitGroup
	got := make([]models.CountryCounts, 20)
	errs := make([]error, 20)
	for i := range got {
		wg.Add(1)
		go func(i int) { defer wg.Done(); got[i], errs[i] = f.get(0) }(i)
	}
	<-f.started // the count began; the others pile up behind it
	time.Sleep(30 * time.Millisecond)
	close(f.gate[0])
	within(t, 2*time.Second, wg.Wait)
	for i := range got {
		if errs[i] != nil || got[i].ListID != 0 {
			t.Fatalf("request %d: %v %v", i, got[i], errs[i])
		}
	}
	if n := f.count(0); n != 1 {
		t.Fatalf("%d counts, want 1", n)
	}
}

// Different scopes at once: never more than one count at a time. A count that holds the slot for
// longer than the wait leaves the others with ErrCountriesBusy, which is not remembered.
func TestCountriesOneSlot(t *testing.T) {
	f := newFakeCountries()
	f.cache.slotWait = 2 * time.Second
	var wg sync.WaitGroup
	for _, k := range []int{0, 5, 7, 5, 7, 0} {
		wg.Add(1)
		go func(k int) {
			defer wg.Done()
			if _, err := f.get(k); err != nil {
				t.Error(err)
			}
		}(k)
	}
	within(t, 2*time.Second, wg.Wait)
	if p := atomic.LoadInt32(&f.peak); p != 1 {
		t.Fatalf("peak %d counts at once, want 1", p)
	}

	f = newFakeCountries()
	f.gate[0] = make(chan struct{})
	go f.get(0)
	<-f.started
	if _, err := f.get(5); !errors.Is(err, ErrCountriesBusy) {
		t.Fatalf("scope 5 while 0 holds the slot: %v, want ErrCountriesBusy", err)
	}
	close(f.gate[0])
	// Nothing was counted for 5, so nothing is kept: the next request counts.
	within(t, 2*time.Second, func() {
		if _, err := f.get(5); err != nil {
			t.Error(err)
		}
	})
	if n := f.count(5); n != 1 {
		t.Fatalf("scope 5 counted %d times, want 1", n)
	}
}

// A failure is given to everyone who waited, kept for a minute, and counted again after it.
func TestCountriesFailureKeptForAMinute(t *testing.T) {
	f := newFakeCountries()
	boom := errors.New("boom")
	f.fail[0] = boom
	f.gate[0] = make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Add(1)
		go func(i int) { defer wg.Done(); _, errs[i] = f.get(0) }(i)
	}
	<-f.started
	time.Sleep(20 * time.Millisecond)
	close(f.gate[0])
	within(t, 2*time.Second, wg.Wait)
	for i, err := range errs {
		if !errors.Is(err, boom) {
			t.Fatalf("waiter %d: %v", i, err)
		}
	}
	f.advance(59 * time.Second)
	if _, err := f.get(0); !errors.Is(err, boom) || f.count(0) != 1 {
		t.Fatalf("within the minute: %v, %d counts", err, f.count(0))
	}
	f.advance(2 * time.Second)
	f.mu.Lock()
	delete(f.fail, 0)
	f.mu.Unlock()
	if _, err := f.get(0); err != nil || f.count(0) != 2 {
		t.Fatalf("after the minute: %v, %d counts, want a new count that works", err, f.count(0))
	}
}

// An answer is kept ten minutes.
func TestCountriesAnswerKeptTenMinutes(t *testing.T) {
	f := newFakeCountries()
	f.get(3)
	f.advance(9*time.Minute + 59*time.Second)
	f.get(3)
	if f.count(3) != 1 {
		t.Fatalf("%d counts within 10 minutes, want 1", f.count(3))
	}
	f.advance(2 * time.Second)
	f.get(3)
	if f.count(3) != 2 {
		t.Fatalf("%d counts after 10 minutes, want 2", f.count(3))
	}
}

// A reset while a count runs: the old answer goes to those who already waited for it, is not
// kept, and a request after the reset starts a count of its own and gets the new data.
func TestCountriesResetDuringCount(t *testing.T) {
	f := newFakeCountries()
	f.cache.slotWait = 2 * time.Second
	f.version = 1
	f.gate[0] = make(chan struct{})
	old := make(chan models.CountryCounts, 1)
	go func() { out, _ := f.get(0); old <- out }()
	<-f.started

	f.cache.reset()
	f.mu.Lock()
	f.version = 2
	f.mu.Unlock()
	fresh := make(chan models.CountryCounts, 1)
	go func() { out, _ := f.get(0); fresh <- out }()
	time.Sleep(30 * time.Millisecond) // the new request queues behind the old count for the slot

	g := f.gate[0]
	f.mu.Lock()
	delete(f.gate, 0) // the new count is not gated
	f.mu.Unlock()
	close(g)
	within(t, 2*time.Second, func() {
		if o := <-old; o.Total != 1 {
			t.Errorf("the request before the reset got version %d, want 1", o.Total)
		}
		if n := <-fresh; n.Total != 2 {
			t.Errorf("the request after the reset got version %d, want 2", n.Total)
		}
	})
	// What is kept is the new answer, not the old one.
	if out, _ := f.get(0); out.Total != 2 || f.count(0) != 2 {
		t.Fatalf("kept answer version %d after %d counts, want version 2 after 2", out.Total, f.count(0))
	}
}

func TestCountriesForgetOnlyOne(t *testing.T) {
	f := newFakeCountries()
	f.get(5)
	f.get(7)
	f.cache.forget(5)
	f.get(5)
	f.get(7)
	if f.count(5) != 2 || f.count(7) != 1 {
		t.Fatalf("counts 5:%d 7:%d, want 2 and 1", f.count(5), f.count(7))
	}
}

// A caller that gives up does not stop the count the others wait for.
func TestCountriesCallerLeaves(t *testing.T) {
	f := newFakeCountries()
	f.gate[0] = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	left := make(chan error, 1)
	go func() { _, err := f.cache.get(ctx, 0, false); left <- err }()
	<-f.started
	stay := make(chan error, 1)
	go func() { _, err := f.get(0); stay <- err }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	if err := <-left; !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller that left: %v", err)
	}
	close(f.gate[0])
	within(t, 2*time.Second, func() {
		if err := <-stay; err != nil {
			t.Errorf("the caller that stayed: %v", err)
		}
	})
	if f.count(0) != 1 {
		t.Fatalf("%d counts", f.count(0))
	}
}

// The rows become countries: codes by size, then the values that are no code, then no value;
// every status of the scope is in every row, a dynamic list has none.
func TestBuildCountryCounts(t *testing.T) {
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	raw := []countryRaw{
		{"KR", "enabled", 5}, {"US", "enabled", 7}, {"US", "blocklisted", 1}, {"FI", "disabled", 10},
		{"", "enabled", 2}, {models.CountryInvalid, "enabled", 40}, {"AA", "enabled", 8}, {"BB", "enabled", 8},
	}
	out := buildCountryCounts(raw, models.CountryBasisSubscribers, at)
	var keys []string
	for _, r := range out.Rows {
		keys = append(keys, r.Key)
	}
	// FI 10; AA, BB and US 8 each (US is 7+1): ties by code.
	want := []string{"FI", "AA", "BB", "US", "KR", models.CountryInvalid, ""}
	if len(keys) != len(want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys %v, want %v", keys, want)
		}
	}
	if out.Total != 81 || out.ByStatus["enabled"] != 70 || out.ByStatus["blocklisted"] != 1 || out.ByStatus["disabled"] != 10 {
		t.Fatalf("total %d by status %v", out.Total, out.ByStatus)
	}
	for _, r := range out.Rows {
		if len(r.ByStatus) != 3 {
			t.Fatalf("row %q has statuses %v, want all three", r.Key, r.ByStatus)
		}
	}
	if out.Basis != models.CountryBasisSubscribers || !out.ComputedAt.Equal(at) {
		t.Fatalf("basis %q at %v", out.Basis, out.ComputedAt)
	}

	dyn := buildCountryCounts([]countryRaw{{"US", "", 4}, {"", "", 1}}, models.CountryBasisDynamic, at)
	if dyn.Total != 5 || len(dyn.ByStatus) != 0 || len(dyn.Rows[0].ByStatus) != 0 || dyn.Rows[1].Key != "" {
		t.Fatalf("dynamic %+v", dyn)
	}
	none := buildCountryCounts(nil, models.CountryBasisSubscriptions, at)
	if none.Total != 0 || none.Rows == nil || len(none.Rows) != 0 || len(none.ByStatus) != 3 {
		t.Fatalf("empty scope %+v", none)
	}
}
