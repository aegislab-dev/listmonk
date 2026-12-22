package core

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	urlpkg "net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/goyesql/v2"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/knadh/listmonk/internal/migrations"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// AXM_TEST_DB_URL must name a disposable database. Each test owns a separate schema.
func dynamicTestDB(t *testing.T) (*sqlx.DB, map[string]string, string) {
	t.Helper()
	return dynamicTestDBUntil(t, "")
}

// dynamicTestDBUntil installs schema.sql up to (not including) the line that starts with stop; "" installs all
// of it. A block that is the last one of the file gives the database as the version before it left it.
func dynamicTestDBUntil(t *testing.T, stop string) (*sqlx.DB, map[string]string, string) {
	t.Helper()
	url := os.Getenv("AXM_TEST_DB_URL")
	if url == "" {
		t.Skip("AXM_TEST_DB_URL not set")
	}
	db, err := sqlx.Connect("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(4)
	// The cmd package's DB tests set up the same database at the same time. The lock (one
	// implicit transaction for the whole string) keeps the two from creating the extension at once.
	db.MustExec("SELECT pg_advisory_xact_lock(741919); CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public; ALTER EXTENSION pgcrypto SET SCHEMA public")
	name := fmt.Sprintf("axm_test_%d", time.Now().UnixNano())
	db.MustExec("CREATE SCHEMA " + pq.QuoteIdentifier(name))
	db.Close()
	if strings.HasPrefix(url, "postgres") {
		u, err := urlpkg.Parse(url)
		if err != nil {
			t.Fatal(err)
		}
		v := u.Query()
		v.Set("search_path", name)
		u.RawQuery = v.Encode()
		url = u.String()
	} else {
		url += " search_path=" + name
	}
	db, err = sqlx.Connect("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(4)
	t.Cleanup(func() { db.Exec("DROP SCHEMA " + pq.QuoteIdentifier(name) + " CASCADE"); db.Close() })
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "../..")
	raw, err := os.ReadFile(filepath.Join(root, "schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if stop != "" {
		i := strings.Index(string(raw), stop)
		if i < 0 {
			t.Fatal("schema.sql has no " + stop)
		}
		raw = raw[:i]
	}
	db.MustExec(string(raw))
	// Destructive schema.sql must never fall back to public during installation.
	// Add public only afterwards, to resolve pgcrypto functions in named queries.
	db.Close()
	if strings.HasPrefix(url, "postgres") {
		u, err := urlpkg.Parse(url)
		if err != nil {
			t.Fatal(err)
		}
		v := u.Query()
		v.Set("search_path", name+",public")
		u.RawQuery = v.Encode()
		url = u.String()
	} else {
		url += ",public"
	}
	db, err = sqlx.Connect("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(4)
	queries := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(root, "queries/*.sql"))
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := goyesql.ParseBytes(b)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range parsed {
			queries[k] = v.Query
		}
	}
	return db, queries, string(raw)
}
func dbIDs(t *testing.T, db *sqlx.DB, q string, args ...any) []int {
	t.Helper()
	ids := []int{}
	if err := db.Select(&ids, q, args...); err != nil {
		t.Fatal(err, q)
	}
	return ids
}
func wantIDs(t *testing.T, got, want []int) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("IDs got %v want %v", got, want)
	}
}
func testList(db *sqlx.DB, filter any, optin string) int {
	var id int
	db.Get(&id, `INSERT INTO lists(uuid,name,type,optin,axm_filter) VALUES(gen_random_uuid(),'Synthetic','private',$1,$2::jsonb) RETURNING id`, optin, filter)
	return id
}
func testSub(db *sqlx.DB, attrs, status string) int {
	var id int
	if err := db.Get(&id, `INSERT INTO subscribers(uuid,email,name,status,attribs) VALUES(gen_random_uuid(),gen_random_uuid()::text||'@example.invalid','Synthetic',$1,$2::jsonb) RETURNING id`, status, attrs); err != nil {
		panic(err)
	}
	return id
}
func testFilter(base string, ids []int) string {
	b, _ := json.Marshal(DynamicFilter{Version: 1, Base: DynamicBase{Type: base, Lists: ids}, Match: "all", Conditions: []DynamicCondition{{Key: "plan", Op: "eq", Value: func() *string { s := "pro"; return &s }()}}})
	return string(b)
}
func testCore(t *testing.T, db *sqlx.DB, q map[string]string) *Core {
	t.Helper()
	queries := &models.Queries{}
	// Scan only the statements used here; production scans the complete map at startup.
	typ := reflect.ValueOf(queries).Elem()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Type().Field(i)
		name := field.Tag.Get("query")
		raw := q[name]
		if raw == "" {
			continue
		}
		if typ.Field(i).Kind() == reflect.String {
			typ.Field(i).SetString(raw)
		} else if !strings.Contains(raw, "%") {
			stmt, err := db.Preparex(models.WithReactionCandidates(name, raw, q["axm-reaction-candidates"]))
			if err != nil {
				t.Fatal(field.Name, err)
			}
			t.Cleanup(func() { stmt.Close() })
			typ.Field(i).Set(reflect.ValueOf(stmt))
		}
	}
	return New(&Opt{DB: db, Queries: queries, Log: log.New(io.Discard, "", 0), I18n: &i18n.I18n{}}, nil)
}

func TestDynamicDBOperators(t *testing.T) {
	db, _, _ := dynamicTestDB(t)
	cases := []struct {
		attrs, key, op, value string
		want                  bool
	}{
		{`{"x":"Pro"}`, "x", "eq", "Pro", true}, {`{"x":"Pro"}`, "x", "eq", "pro", false},
		{`{"x":12}`, "x", "eq", "12", true}, {`{"x":false}`, "x", "eq", "false", true},
		{`{"x":{}}`, "x", "eq", "{}", false}, {`{"x":[]}`, "x", "eq", "[]", false},
		{`{"x":"a%_b'\\c"}`, "x", "contains", `%_b'\`, true},
		{`{"x":"Pro"}`, "x", "contains", "pR", true}, {`{"x":false}`, "x", "contains", "als", true},
		{`{"회사명":"서울 회사"}`, "회사명", "contains", "서울", true},
		{`{}`, "x", "empty", "", true}, {`{"x":null}`, "x", "empty", "", true},
		{`{"x":" \t\n\r"}`, "x", "empty", "", true}, {`{"x":[]}`, "x", "empty", "", true},
		{`{"x":{}}`, "x", "empty", "", false}, {`{"x":false}`, "x", "empty", "", false},
		{`{"tags":["vip",1]}`, "tags", "has", "vip", true}, {`{"tags":[1]}`, "tags", "has", "1", false},
		{`{"tags":"vip"}`, "tags", "has", "vip", false}, {`{"x":"pro"}`, "x", "SQL", "pro", false},
	}
	for i, tc := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			c := map[string]any{"key": tc.key, "op": tc.op}
			if tc.op != "empty" {
				c["value"] = tc.value
			}
			raw, _ := json.Marshal(map[string]any{"version": 1, "match": "all", "conditions": []any{c}})
			var got bool
			if err := db.Get(&got, `SELECT axm_filter_match($1::jsonb,$2::jsonb)`, tc.attrs, string(raw)); err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	for _, match := range []string{"all", "any"} {
		f := fmt.Sprintf(`{"version":1,"match":%q,"conditions":[{"key":"x","op":"eq","value":"yes"},{"key":"y","op":"empty"}]}`, match)
		var got bool
		db.Get(&got, `SELECT axm_filter_match('{"x":"no"}'::jsonb,$1::jsonb)`, f)
		if got != (match == "any") {
			t.Fatal(match, got)
		}
	}
	for _, raw := range []string{`{}`, `{"version":1,"match":"all","conditions":[]}`, `{"version":1,"match":"all","conditions":{}}`} {
		var got bool
		if err := db.Get(&got, `SELECT axm_filter_match('{}',$1::jsonb)`, raw); err != nil || got {
			t.Fatal(raw, got, err)
		}
	}
}

func TestDynamicDBNumericOperators(t *testing.T) {
	db, _, _ := dynamicTestDB(t)
	match := func(attrs string, cond map[string]any) (bool, error) {
		raw, _ := json.Marshal(map[string]any{"version": 1, "match": "all", "conditions": []any{cond}})
		var got bool
		err := db.Get(&got, `SELECT axm_filter_match($1::jsonb,$2::jsonb)`, attrs, string(raw))
		return got, err
	}
	// Attribute values read as numbers, compared with 100000.
	for attrs, n := range map[string]int{
		`{"x":100000}`: 0, `{"x":1e5}`: 0, `{"x":"100000"}`: 0, `{"x":"100,000"}`: 0, `{"x":" 1e5 "}`: 0,
		`{"x":"1E+05"}`: 0, `{"x":"+100000.00"}`: 0, `{"x":"\t100,000.\r\n"}`: 0,
		`{"x":100000.01}`: 1, `{"x":"100,000.01"}`: 1, `{"x":"1,234,567"}`: 1, `{"x":"2e5"}`: 1, `{"x":1e400}`: 1,
		`{"x":99999}`: -1, `{"x":"99,999.99"}`: -1, `{"x":"-100,000"}`: -1, `{"x":".5"}`: -1, `{"x":0}`: -1, `{"x":"-1e99"}`: -1,
	} {
		for op, want := range map[string]bool{"gte": n >= 0, "gt": n > 0, "lte": n <= 0, "lt": n < 0} {
			got, err := match(attrs, map[string]any{"key": "x", "op": op, "value": "100000"})
			if err != nil || got != want {
				t.Fatalf("%s %s: got %v want %v (%v)", attrs, op, got, want, err)
			}
		}
		got, err := match(attrs, map[string]any{"key": "x", "op": "between", "value": "100000", "value2": "100000.01"})
		if err != nil || got != (n == 0) {
			t.Fatalf("%s between: got %v (%v)", attrs, got, err)
		}
		got, err = match(attrs, map[string]any{"key": "x", "op": "not_number"})
		if err != nil || got {
			t.Fatalf("%s not_number: got %v (%v)", attrs, got, err)
		}
	}
	// Anything else matches no numeric condition and never fails the query. Only a present,
	// non-blank value counts as "not a number" in the preview diagnostic.
	for attrs, present := range map[string]bool{
		`{"x":"100,000원"}`: true, `{"x":"₩100,000"}`: true, `{"x":"10만"}`: true, `{"x":"1,00"}`: true, `{"x":"12,34"}`: true,
		`{"x":"1,2345"}`: true, `{"x":"abc"}`: true, `{"x":"1e999"}`: true, `{"x":"１００"}`: true, `{"x":"1 000"}`: true,
		`{"x":"NaN"}`: true, `{"x":"Infinity"}`: true, `{"x":"0x10"}`: true, `{"x":"--1"}`: true, `{"x":"1e"}`: true,
		`{"x":"."}`: true, `{"x":"50%"}`: true, `{"x":"` + strings.Repeat("1", 65) + `"}`: true,
		`{"x":true}`: true, `{"x":["1"]}`: true, `{"x":{"n":1}}`: true,
		`{}`: false, `{"x":null}`: false, `{"x":""}`: false, `{"x":" \t"}`: false, `{"x":[]}`: false, `{"X":5}`: false,
	} {
		for _, op := range []string{"gte", "gt", "lte", "lt", "between"} {
			for _, value := range []string{"100000", "-1", "0"} {
				got, err := match(attrs, map[string]any{"key": "x", "op": op, "value": value, "value2": "200000"})
				if err != nil || got {
					t.Fatalf("%s %s %s: got %v (%v)", attrs, op, value, got, err)
				}
			}
		}
		got, err := match(attrs, map[string]any{"key": "x", "op": "not_number"})
		if err != nil || got != present {
			t.Fatalf("%s not_number: got %v want %v (%v)", attrs, got, present, err)
		}
	}
	// A condition value the API would have rejected matches nobody instead of failing.
	for _, cond := range []map[string]any{
		{"key": "x", "op": "gte", "value": "many"}, {"key": "x", "op": "lt"}, {"key": "x", "op": "gte", "value": 5},
		{"key": "x", "op": "between", "value": "1"}, {"key": "x", "op": "between", "value": "1", "value2": "1,00"},
	} {
		if got, err := match(`{"x":5}`, cond); err != nil || (got && cond["value"] != 5) {
			t.Fatalf("%v: got %v (%v)", cond, got, err)
		}
	}
	// Numeric and text conditions combine under both match modes.
	for match, want := range map[string]bool{"all": false, "any": true} {
		f := fmt.Sprintf(`{"version":1,"match":%q,"conditions":[{"key":"x","op":"gte","value":"10"},{"key":"plan","op":"eq","value":"pro"}]}`, match)
		var got bool
		if err := db.Get(&got, `SELECT axm_filter_match('{"x":"9","plan":"pro"}'::jsonb,$1::jsonb)`, f); err != nil || got != want {
			t.Fatal(match, got, err)
		}
	}
}

// Preview, recalculated members, subscriber queries and campaign batches read numbers the same way.
func TestDynamicDBNumericPaths(t *testing.T) {
	db, q, _ := dynamicTestDB(t)
	c := testCore(t, db, q)
	base := testList(db, nil, "single")
	ids := []int{}
	for _, attrs := range []string{
		`{"amount":150000}`, `{"amount":"100,000"}`, `{"amount":" 1e5 "}`, `{"amount":"99999"}`,
		`{"amount":"100,000원"}`, `{"amount":""}`, `{}`, `{"amount":"abc"}`, `{"amount":"50,000.5"}`,
	} {
		id := testSub(db, attrs, "enabled")
		ids = append(ids, id)
		db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'confirmed')`, id, base)
	}
	str := func(s string) *string { return &s }
	for _, tc := range []struct {
		name      string
		cond      DynamicCondition
		want      []int
		notNumber int
	}{
		{"at least", DynamicCondition{Key: "amount", Op: "gte", Value: str("100,000")}, []int{ids[0], ids[1], ids[2]}, 2},
		{"more than", DynamicCondition{Key: "amount", Op: "gt", Value: str("100000")}, []int{ids[0]}, 2},
		{"at most", DynamicCondition{Key: "amount", Op: "lte", Value: str("1e5")}, []int{ids[1], ids[2], ids[3], ids[8]}, 2},
		{"less than", DynamicCondition{Key: "amount", Op: "lt", Value: str("100000")}, []int{ids[3], ids[8]}, 2},
		{"between", DynamicCondition{Key: "amount", Op: "between", Value: str("50000"), Value2: str("100000")}, []int{ids[3], ids[8]}, 2},
		{"text only", DynamicCondition{Key: "amount", Op: "contains", Value: str("원")}, []int{ids[4]}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, _ := json.Marshal(DynamicFilter{Version: 1, Base: DynamicBase{Type: "lists", Lists: []int{base}}, Match: "all", Conditions: []DynamicCondition{tc.cond}})
			f, err := ValidateDynamicFilter(raw)
			if err != nil {
				t.Fatal(err)
			}
			p, err := c.PreviewDynamicFilter(f, 0, 3)
			if err != nil || p.Count != len(tc.want) || p.NotNumber != tc.notNumber {
				t.Fatalf("preview %+v want %d/%d (%v)", p, len(tc.want), tc.notNumber, err)
			}
			// The sample is the first members by ID with only the condition's attribute.
			if len(p.Sample) != min(3, len(tc.want)) {
				t.Fatalf("sample %+v", p.Sample)
			}
			for i, s := range p.Sample {
				var want string
				db.Get(&want, `SELECT (attribs->'amount')::text FROM subscribers WHERE id=$1`, tc.want[i])
				if s.ID != tc.want[i] || s.Name != "Synthetic" || !strings.HasSuffix(s.Email, "@example.invalid") ||
					len(s.Attribs) != 1 || string(s.Attribs["amount"]) != want {
					t.Fatalf("sample row %d: %+v want %d %s", i, s, tc.want[i], want)
				}
			}
			if none, err := c.PreviewDynamicFilter(f, 0, 0); err != nil || none.Sample != nil || none.Count != p.Count {
				t.Fatalf("preview without sample: %+v (%v)", none, err)
			}
			saved, _ := json.Marshal(f)
			dynamic := testList(db, string(saved), "single")
			wantIDs(t, dbIDs(t, db, `SELECT * FROM axm_dynamic_list_members($1)`, dynamic), tc.want)
			out, n, err := c.QuerySubscribers("", "", []int{dynamic}, "", "asc", "", 0, 100)
			if err != nil || n != len(tc.want) {
				t.Fatal(n, err)
			}
			actual := []int{}
			for _, s := range out {
				actual = append(actual, s.ID)
			}
			wantIDs(t, actual, tc.want)
			l, err := c.GetList(dynamic, "")
			if err != nil || l.SubscriberCount != len(tc.want) {
				t.Fatal(l.SubscriberCount, err)
			}
			var camp int
			if err := db.Get(&camp, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger,type,status) VALUES(gen_random_uuid(),'Synthetic','Synthetic','test@example.invalid','body','email','regular','running') RETURNING id`); err != nil {
				t.Fatal(err)
			}
			db.MustExec(`INSERT INTO campaign_lists(campaign_id,list_id,list_name) VALUES($1,$2,'Synthetic')`, camp, dynamic)
			rows, err := db.Queryx(q["next-campaigns"], pq.Array([]int{}), nil)
			if err != nil {
				t.Fatal(err)
			}
			rows.Close()
			var toSend, max int
			db.QueryRow(`SELECT to_send,max_subscriber_id FROM campaigns WHERE id=$1`, camp).Scan(&toSend, &max)
			if toSend != len(tc.want) {
				t.Fatalf("to_send %d want %d", toSend, len(tc.want))
			}
			actual = []int{}
			for after := 0; ; {
				var batch []models.Subscriber
				if err := db.Select(&batch, q["next-campaign-subscribers-dynamic"], camp, "regular", after, max, pq.Array([]int{dynamic}), 2); err != nil {
					t.Fatal(err)
				}
				if len(batch) == 0 {
					break
				}
				for _, s := range batch {
					actual = append(actual, s.ID)
					after = s.ID
				}
			}
			wantIDs(t, actual, tc.want)
			db.MustExec(`UPDATE campaigns SET status='finished' WHERE id=$1`, camp)
		})
	}
}

// The excluded counts explain the whole gap between matching subscribers of the base and members.
func TestDynamicDBPreviewExcluded(t *testing.T) {
	db, q, _ := dynamicTestDB(t)
	c := testCore(t, db, q)
	single := testList(db, nil, "single")
	double := testList(db, nil, "double")
	other := testList(db, nil, "single")
	filter := testFilter("lists", []int{single, double})
	dynamic := testList(db, filter, "single")
	f, _ := ValidateDynamicFilter([]byte(filter))
	sub := func(attrs, status string, rows ...any) int {
		// A blocklisted person is blocked after the rows are written (they get no new rows, LST-112).
		ins := status
		if status == "blocklisted" {
			ins = "enabled"
		}
		id := testSub(db, attrs, ins)
		for i := 0; i < len(rows); i += 2 {
			db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,$3)`, id, rows[i], rows[i+1])
		}
		if status == "blocklisted" {
			db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, id)
		}
		return id
	}
	pro := `{"plan":"pro","secret":"hidden"}`
	member := sub(pro, "enabled", single, "unconfirmed")
	sub(pro, "enabled", double, "confirmed", single, "unsubscribed") // member through the double list
	sub(pro, "blocklisted", single, "confirmed")                     // blocklisted
	sub(pro, "blocklisted", single, "unsubscribed")                  // blocklisted counts once
	sub(pro, "enabled", single, "unsubscribed")                      // unsubscribed from the base
	sub(pro, "enabled", double, "unconfirmed")                       // unconfirmed double opt-in
	sub(pro, "enabled", single, "unsubscribed", double, "unconfirmed")
	optedOut := sub(pro, "enabled", single, "confirmed")
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unsubscribed')`, optedOut, dynamic)
	sub(pro, "enabled", other, "confirmed")                   // never in a base list: not counted
	sub(pro, "enabled")                                       // no subscription at all: not counted
	sub(`{"plan":"free"}`, "enabled", single, "unsubscribed") // does not match the conditions

	p, err := c.PreviewDynamicFilter(f, dynamic, 10)
	if err != nil || p.Count != 2 || p.Excluded != (DynamicExcluded{Blocklisted: 2, Unsubscribed: 3, OptedOut: 1}) {
		t.Fatalf("saved list: %+v (%v)", p, err)
	}
	if len(p.Sample) != 2 || p.Sample[0].ID != member || string(p.Sample[0].Attribs["plan"]) != `"pro"` || len(p.Sample[0].Attribs) != 1 {
		t.Fatalf("sample must hold only condition attributes: %+v", p.Sample)
	}
	// Before saving there is no list to have unsubscribed from.
	p, err = c.PreviewDynamicFilter(f, 0, 10)
	if err != nil || p.Count != 3 || p.Excluded != (DynamicExcluded{Blocklisted: 2, Unsubscribed: 3}) {
		t.Fatalf("new list: %+v (%v)", p, err)
	}
	// With every subscriber as the base, the other list's subscription is a valid base too.
	all, _ := ValidateDynamicFilter([]byte(testFilter("all", nil)))
	p, err = c.PreviewDynamicFilter(all, 0, 10)
	if err != nil || p.Count != 4 || p.Excluded != (DynamicExcluded{Blocklisted: 2, Unsubscribed: 3}) {
		t.Fatalf("all base: %+v (%v)", p, err)
	}
	var candidates int
	db.Get(&candidates, `SELECT COUNT(*) FROM subscribers s WHERE axm_filter_match(s.attribs, $1::jsonb)
		AND EXISTS (SELECT 1 FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id WHERE sl.subscriber_id = s.id AND l.axm_filter IS NULL)`, testFilter("all", nil))
	if candidates != p.Count+p.Excluded.Blocklisted+p.Excluded.Unsubscribed+p.Excluded.OptedOut {
		t.Fatalf("excluded counts do not explain the gap: %d candidates, %+v", candidates, p)
	}
}

func TestDynamicDBMembershipAndQueries(t *testing.T) {
	db, q, _ := dynamicTestDB(t)
	c := testCore(t, db, q)
	single := testList(db, nil, "single")
	double := testList(db, nil, "double")
	filter := testFilter("lists", []int{single, double})
	dynamic := testList(db, filter, "single")
	ids := []int{}
	for i := 0; i < 7; i++ {
		ids = append(ids, testSub(db, `{"plan":"pro"}`, "enabled"))
	}
	// Single valid, double unconfirmed, double confirmed, unsubscribed, blocklisted, orphan, excluded.
	for i, row := range []struct {
		list   int
		status string
	}{{single, "unconfirmed"}, {double, "unconfirmed"}, {double, "confirmed"}, {single, "unsubscribed"}, {single, "confirmed"}, {0, ""}, {single, "confirmed"}} {
		if row.list > 0 {
			db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,$3)`, ids[i], row.list, row.status)
		}
	}
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unsubscribed')`, ids[6], dynamic)
	// The fifth is blocklisted after its row is written (a blocklisted person gets no new rows, LST-112).
	db.MustExec(`UPDATE subscribers SET status='blocklisted' WHERE id=$1`, ids[4])
	want := []int{ids[0], ids[2]}
	wantIDs(t, dbIDs(t, db, `SELECT * FROM axm_dynamic_list_members($1)`, dynamic), want)
	all := testFilter("all", nil)
	var count int
	db.Get(&count, q["axm-preview-dynamic-filter"], all, dynamic)
	if count != 2 {
		t.Fatal(count)
	}
	// Members are recalculated without adding relationship rows.
	db.MustExec(`UPDATE subscribers SET attribs='{}' WHERE id=$1`, ids[0])
	wantIDs(t, dbIDs(t, db, `SELECT * FROM axm_dynamic_list_members($1)`, dynamic), []int{ids[2]})
	db.MustExec(`UPDATE subscribers SET attribs='{"plan":"pro"}' WHERE id=$1`, ids[0])
	for _, source := range [][]int{{dynamic}, {dynamic, single}} {
		out, n, err := c.QuerySubscribers("", "", source, "", "asc", "", 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(out) != n {
			t.Fatal(len(out), n)
		}
		actual := []int{}
		for _, s := range out {
			actual = append(actual, s.ID)
		}
		if len(source) == 1 {
			wantIDs(t, actual, want)
		} else {
			wantIDs(t, actual, []int{ids[0], ids[2], ids[3], ids[4], ids[6]})
		}
	}
	out, n, err := c.QuerySubscribers("", "", []int{dynamic}, "unsubscribed", "asc", "", 0, 100)
	if err != nil || n != 1 || len(out) != 1 || out[0].ID != ids[6] {
		t.Fatal(out, n, err)
	}
	export, err := c.ExportSubscribers("", "", nil, []int{dynamic}, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	exported := []int{}
	for {
		rows, err := export()
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			exported = append(exported, r.ID)
		}
	}
	wantIDs(t, exported, want)
	target := testList(db, nil, "single")
	if err := c.AddSubscriptionsByQuery("", "", []int{dynamic}, []int{target}, "confirmed", ""); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, dbIDs(t, db, `SELECT subscriber_id FROM subscriber_lists WHERE list_id=$1 ORDER BY subscriber_id`, target), want)
	if err := c.DeleteSubscriptionsByQuery("", "", []int{dynamic}, []int{target}, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.AddSubscriptionsByQuery("", "", []int{dynamic}, []int{target}, "confirmed", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.UnsubscribeListsByQuery("", "", []int{dynamic}, []int{target}, ""); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, dbIDs(t, db, `SELECT subscriber_id FROM subscriber_lists WHERE list_id=$1 AND status='unsubscribed' ORDER BY subscriber_id`, target), want)
	// Counts and nullable JSON scan through actual Core create/get/update paths.
	l, err := c.GetList(dynamic, "")
	if err != nil || l.AxmFilter == nil || l.SubscriberCount != 2 {
		t.Fatal(l, err)
	}
	lists, _, err := c.QueryLists("", "", "", "", nil, "", "", true, nil, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lists {
		if l.ID == dynamic && l.SubscriberCount != 2 {
			t.Fatal(l)
		}
	}
	db.MustExec(`DELETE FROM lists WHERE id=ANY($1::int[])`, pq.Array([]int{single, double}))
	wantIDs(t, dbIDs(t, db, `SELECT * FROM axm_dynamic_list_members($1)`, dynamic), []int{})
}

func TestDynamicDBUnlimitedMembersMatchBounded(t *testing.T) {
	db, _, _ := dynamicTestDB(t)

	single := testList(db, nil, "single")
	double := testList(db, nil, "double")
	exclude := testList(db, nil, "single")
	var ids []int
	for _, attrs := range []string{
		`{"value":42}`, `{"value":"42"}`, `{"value":true}`, `{"value":"true"}`,
		`{"value":[42]}`, `{"value":{"number":42}}`, `{"value":null}`, `{"value":"pro"}`, `{}`,
	} {
		id := testSub(db, attrs, "enabled")
		ids = append(ids, id)
		db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'confirmed'),($1,$3,'confirmed')`, id, single, double)
	}
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unsubscribed')`, ids[0], exclude)
	// A full range can use the attribute scan; the small ranges below use the scoped query.
	db.MustExec(`WITH filler AS (
		INSERT INTO subscribers(uuid,email,name,status)
		SELECT gen_random_uuid(), 'comparison-'||n||'@example.invalid', 'Comparison', 'enabled'
		FROM generate_series(1, 4096) n RETURNING id
	) INSERT INTO subscriber_lists(subscriber_id,list_id,status)
	SELECT id,$1,'confirmed' FROM filler`, single)

	base := fmt.Sprintf(`"base":{"type":"lists","lists":[%d,%d]}`, single, double)
	rules := map[string]string{
		"text equality":             v2Filter("lists", []int{single}, []int{exclude}, eq("value", "pro")),
		"numeric and text equality": `{"version":1,` + base + `,"match":"all","conditions":[{"key":"value","op":"eq","value":"42"}]}`,
		"boolean and text equality": `{"version":1,"base":{"type":"all"},"match":"any","conditions":[{"key":"value","op":"eq","value":"true"}]}`,
		"multiple conditions":       `{"version":1,` + base + `,"match":"all","conditions":[{"key":"value","op":"gte","value":"40"},{"key":"value","op":"lte","value":"45"}]}`,
		"contains":                  `{"version":1,` + base + `,"match":"all","conditions":[{"key":"value","op":"contains","value":"ro"}]}`,
		"v2 with equality":          v2Filter("lists", []int{single}, []int{exclude}, eq("value", "42")),
		"v2 without conditions":     v2Filter("all", nil, []int{exclude}),
		"malformed condition":       `{"version":1,` + base + `,"match":"all","conditions":[{"key":42,"op":"eq","value":"42"}]}`,
	}
	for name, filter := range rules {
		t.Run(name, func(t *testing.T) {
			list := testList(db, filter, "single")
			db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unsubscribed')`, ids[5], list)
			for _, bounds := range [][2]int{{0, 2147483647}, {0, ids[len(ids)-1]}, {ids[0], ids[3]}} {
				got := dbIDs(t, db, `SELECT * FROM axm_dynamic_list_members($1, $2, $3) ORDER BY 1`, list, bounds[0], bounds[1])
				want := dbIDs(t, db, `SELECT * FROM axm_filter_members($1, $2, $3, $4, 2147483647) ORDER BY 1`, filter, list, bounds[0], bounds[1])
				wantIDs(t, got, want)
			}
		})
	}
}

func TestDynamicDBTriggerPaths(t *testing.T) {
	db, q, _ := dynamicTestDB(t)
	normal := testList(db, nil, "single")
	dynamic := testList(db, testFilter("all", nil), "single")
	targets := pq.Array([]int{normal, dynamic})
	var sub int
	if err := db.Get(&sub, q["insert-subscriber"], "10000000-0000-0000-0000-000000000001", "insert@example.invalid", "Synthetic", "enabled", `{}`, targets, pq.Array([]string{}), "confirmed"); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Queryx(q["upsert-subscriber"], "10000000-0000-0000-0000-000000000002", "upsert@example.invalid", "Synthetic", `{}`, targets, "confirmed", true, true)
	if err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if _, err := db.Exec(q["update-subscriber-with-lists"], sub, "insert@example.invalid", "Updated", "enabled", `{}`, targets, pq.Array([]string{}), "confirmed", true, pq.Array([]int{}), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(q["add-subscribers-to-lists"], pq.Array([]int{sub}), targets, "confirmed"); err != nil {
		t.Fatal(err)
	}
	c := testCore(t, db, q)
	if err := c.AddSubscriptionsByQuery("", "", nil, []int{normal, dynamic}, "confirmed", ""); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, dbIDs(t, db, `SELECT subscriber_id FROM subscriber_lists WHERE list_id=$1`, dynamic), []int{})
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unsubscribed')`, sub, dynamic)
	db.MustExec(`UPDATE subscriber_lists SET status='confirmed' WHERE list_id=$1`, dynamic)
	wantIDs(t, dbIDs(t, db, `SELECT subscriber_id FROM subscriber_lists WHERE list_id=$1 AND status='unsubscribed'`, dynamic), []int{sub})
	var n int
	db.Get(&n, `SELECT COUNT(*) FROM subscriber_lists WHERE list_id=$1`, normal)
	if n != 2 {
		t.Fatal(n)
	}
}

func TestDynamicDBCampaignsAndUnsubscribe(t *testing.T) {
	db, q, _ := dynamicTestDB(t)
	normal := testList(db, nil, "single")
	overlap := testList(db, nil, "single")
	double := testList(db, nil, "double")
	dynamic := testList(db, testFilter("lists", []int{normal}), "single")
	allDynamic := testList(db, testFilter("all", nil), "single")
	ids := []int{}
	for i := 0; i < 5; i++ {
		attrs := `{"plan":"pro"}`
		if i == 2 {
			attrs = `{"plan":"free"}`
		}
		s := testSub(db, attrs, "enabled")
		ids = append(ids, s)
		db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'confirmed')`, s, normal)
	}
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unconfirmed')`, ids[0], double)
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status) VALUES($1,$2,'unsubscribed')`, ids[4], dynamic)
	extra := testSub(db, `{}`, "enabled")
	db.MustExec(`INSERT INTO subscriber_lists(subscriber_id,list_id,status)
		VALUES ($1,$3,'confirmed'),($2,$3,'confirmed')`, ids[0], extra, overlap)
	merged := append(slices.Clone(ids), extra)
	cases := []struct {
		name, typ   string
		lists, want []int
	}{
		{"dynamic", "regular", []int{dynamic}, []int{ids[0], ids[1], ids[3]}},
		{"mixed", "regular", []int{normal, overlap, dynamic}, merged},
		{"regular", "regular", []int{normal}, ids},
		{"regular-overlap", "regular", []int{normal, overlap}, merged},
		{"optin", "optin", []int{double, dynamic}, []int{ids[0]}},
		{"zero", "regular", []int{testList(db, testFilter("lists", []int{99999}), "single")}, []int{}},
	}
	var dynamicCamp int
	for _, tc := range cases {
		for _, batch := range []int{1, 2, 100} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, batch), func(t *testing.T) {
				var camp int
				err := db.Get(&camp, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger,type,status) VALUES(gen_random_uuid(),'Synthetic','Synthetic','test@example.invalid','body','email',$1,'running') RETURNING id`, tc.typ)
				if err != nil {
					t.Fatal(err)
				}
				for _, l := range tc.lists {
					db.MustExec(`INSERT INTO campaign_lists(campaign_id,list_id,list_name) VALUES($1,$2,'Synthetic')`, camp, l)
				}
				rows, err := db.Queryx(q["next-campaigns"], pq.Array([]int{}), nil)
				if err != nil {
					t.Fatal(err)
				}
				rows.Close()
				var toSend, max int
				db.QueryRow(`SELECT to_send,max_subscriber_id FROM campaigns WHERE id=$1`, camp).Scan(&toSend, &max)
				if toSend != len(tc.want) {
					t.Fatalf("to_send %d want %v", toSend, tc.want)
				}
				if len(tc.want) > 0 && max != tc.want[len(tc.want)-1] {
					t.Fatalf("max %d", max)
				}
				actual := []int{}
				after := 0
				query := q["next-campaign-subscribers-dynamic"]
				if tc.name == "regular" || tc.name == "regular-overlap" {
					query = q["next-campaign-subscribers"]
				}
				for i := 0; i < 20; i++ {
					var out []models.Subscriber
					if err := db.Select(&out, query, camp, tc.typ, after, max, pq.Array(tc.lists), batch); err != nil {
						t.Fatal(err)
					}
					if len(out) == 0 {
						break
					}
					if len(out) != min(batch, len(tc.want)-len(actual)) {
						t.Fatalf("after %d: batch had %d rows, want up to %d distinct recipients", after, len(out), batch)
					}
					for _, s := range out {
						actual = append(actual, s.ID)
						after = s.ID
					}
				}
				wantIDs(t, actual, tc.want)
				if tc.name == "dynamic" {
					dynamicCamp = camp
				}
				db.MustExec(`UPDATE campaigns SET status='finished' WHERE id=$1`, camp)
			})
		}
	}
	var campUUID, subUUID string
	db.Get(&campUUID, `SELECT uuid FROM campaigns WHERE id=$1`, dynamicCamp)
	db.Get(&subUUID, `SELECT uuid FROM subscribers WHERE id=$1`, ids[0])
	if _, err := db.Exec(q["unsubscribe-by-campaign"], campUUID, subUUID, false); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, dbIDs(t, db, `SELECT list_id FROM subscriber_lists WHERE subscriber_id=$1 AND status='unsubscribed' ORDER BY list_id`, ids[0]), []int{normal, dynamic})
	wantIDs(t, dbIDs(t, db, `SELECT * FROM axm_dynamic_list_members($1)`, dynamic), []int{ids[1], ids[3]})
	// all-base unsubscribe affects every ordinary subscription, and blocklist still excludes globally.
	var allCamp int
	db.Get(&allCamp, `INSERT INTO campaigns(uuid,name,subject,from_email,body,messenger) VALUES(gen_random_uuid(),'Synthetic','S','test@example.invalid','b','email') RETURNING id`)
	db.MustExec(`INSERT INTO campaign_lists(campaign_id,list_id,list_name) VALUES($1,$2,'Synthetic')`, allCamp, allDynamic)
	db.Get(&campUUID, `SELECT uuid FROM campaigns WHERE id=$1`, allCamp)
	if _, err := db.Exec(q["unsubscribe-by-campaign"], campUUID, subUUID, true); err != nil {
		t.Fatal(err)
	}
	var status string
	db.Get(&status, `SELECT status FROM subscribers WHERE id=$1`, ids[0])
	if status != "blocklisted" {
		t.Fatal(status)
	}
}

func TestDynamicDBMigrationParity(t *testing.T) {
	db, _, schema := dynamicTestDB(t)
	_, file, _, _ := runtime.Caller(0)
	// Each marked schema.sql block must appear verbatim in the migration it names.
	for _, b := range []struct{ start, end, migration string }{
		{"-- AXM dynamic list conditions. Keep this block identical to V6_2_1_axm_4.", "-- AXM dynamic list members and guard.", "v6.2.1-axm.4.go"},
		{"-- AXM dynamic list members and guard. Keep this block identical to V6_2_1_axm_3.", "-- AXM dynamic list planning hints.", "v6.2.1-axm.3.go"},
		{"-- AXM dynamic list planning hints. Keep this block identical to V6_2_1_axm_4.", "-- Verified external reply addresses (AXM).", "v6.2.1-axm.4.go"},
		{"-- AXM list draws and exclude lists. Keep this block identical to V6_2_1_axm_7.", "-- End of AXM list draws and exclude lists.", "v6.2.1-axm.7.go"},
		{"-- AXM team roles. Keep this block identical to V6_2_1_axm_8.", "-- End of AXM team roles.", "v6.2.1-axm.8.go"},
		{"-- AXM suppressed addresses. Keep this block identical to V6_2_1_axm_9.", "-- End of AXM suppressed addresses.", "v6.2.1-axm.9.go"},
		{"-- AXM audit log. Keep this block identical to V6_2_1_axm_10.", "-- End of AXM audit log.", "v6.2.1-axm.10.go"},
		{"-- AXM list trash. Keep this block identical to V6_2_1_axm_11.", "-- End of AXM list trash.", "v6.2.1-axm.11.go"},
		{"-- AXM column presets. Keep this block identical to V6_2_1_axm_12.", "-- End of AXM column presets.", "v6.2.1-axm.12.go"},
		{"-- AXM recent-send exclusion. Keep this block identical to V6_2_1_axm_13.", "-- End of AXM recent-send exclusion.", "v6.2.1-axm.13.go"},
		{"-- AXM bounced addresses (LST-56). Keep this block identical to V6_2_1_axm_16.", "-- End of AXM bounced addresses.", "v6.2.1-axm.16.go"},
		{"-- AXM unbounded dynamic list membership (LST-67). Keep this block identical to V6_2_1_axm_18.", "-- End of AXM unbounded dynamic list membership.", "v6.2.1-axm.18.go"},
		{"-- AXM expired send totals (LST-67). Keep this block identical to V6_2_1_axm_19.", "-- End of AXM expired send totals.", "v6.2.1-axm.19.go"},
		{"-- AXM preserve removed send totals (LST-67). Keep this block identical to V6_2_1_axm_20.", "-- End of AXM preserve removed send totals.", "v6.2.1-axm.20.go"},
		{"-- AXM completed recent-send counts (LST-65). Keep this block identical to V6_2_1_axm_22.", "-- End of AXM completed recent-send counts.", "v6.2.1-axm.22.go"},
		{"-- AXM recent-send counts after subscriber deletion (LST-65). Keep the DDL identical to V6_2_1_axm_23.", "-- End of AXM recent-send counts after subscriber deletion.", "v6.2.1-axm.23.go"},
		{"-- AXM recent-send audience on resume (LST-65). Keep this block identical to V6_2_1_axm_24.", "-- End of AXM recent-send audience on resume.", "v6.2.1-axm.24.go"},
		{"-- AXM delivered audience after subscriber deletion (LST-65). Keep this block identical to V6_2_1_axm_25.", "-- End of AXM delivered audience after subscriber deletion.", "v6.2.1-axm.25.go"},
		{"-- AXM dynamic list picks (LST-101). Keep this block identical to V6_2_1_axm_26.", "-- End of AXM dynamic list picks.", "v6.2.1-axm.26.go"},
		{"-- AXM team SES tenants (LST-108). Keep this block identical to V6_2_1_axm_27.", "-- End of AXM team SES tenants.", "v6.2.1-axm.27.go"},
		{"-- AXM blocked subscriber rows (LST-112). Keep this block identical to V6_2_1_axm_28.", "-- End of AXM blocked subscriber rows.", "v6.2.1-axm.28.go"},
		{"-- AXM block state (LST-117). Keep this block identical to V6_2_1_axm_29.", "-- End of AXM block state.", "v6.2.1-axm.29.go"},
	} {
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../migrations", b.migration))
		if err != nil {
			t.Fatal(err)
		}
		start := strings.Index(schema, b.start)
		if start < 0 {
			t.Fatal("missing schema block: " + b.start)
		}
		end := strings.Index(schema[start:], b.end)
		if end < 0 {
			t.Fatal("missing schema block boundary: " + b.end)
		}
		// The block's own marker line names the migration; compare what follows it.
		block := strings.TrimSpace(strings.TrimPrefix(schema[start:start+end], b.start))
		if strings.HasSuffix(b.migration, "v6.2.1-axm.23.go") {
			// Fresh schema wraps .23's table lock in a transaction for psql; the migration
			// function supplies the transaction around the same DDL itself.
			block = strings.TrimPrefix(block, "BEGIN;")
			block = strings.TrimSuffix(block, "COMMIT;")
			block = strings.TrimSpace(block)
		}
		if block == "" || !strings.Contains(string(raw), block) {
			t.Fatal("schema and migration SQL differ: " + b.start)
		}
	}
	defs := func() []string {
		var out []string
		err := db.Select(&out, `SELECT pg_get_functiondef(p.oid) FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname=current_schema() AND proname LIKE 'axm_%' ORDER BY proname`)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := defs()
	// The columns, constraints and triggers of the tables a block touches: a fresh schema and an upgraded one must agree.
	objs := func() []string {
		var out []string
		for _, q := range []string{
			`SELECT table_name||'.'||column_name||' '||data_type||' '||is_nullable||' '||COALESCE(column_default,'') FROM information_schema.columns WHERE table_schema=current_schema() AND column_name LIKE 'axm_%block%' ORDER BY 1`,
			`SELECT conrelid::regclass::text||' '||conname||' '||pg_get_constraintdef(oid)||' '||convalidated FROM pg_constraint WHERE conname='axm_inactive_by_block_unsub' ORDER BY 1`,
			`SELECT regexp_replace(pg_get_triggerdef(t.oid), 'ON \S+\.', 'ON ') FROM pg_trigger t WHERE NOT tgisinternal AND tgname LIKE 'axm\_block\_%' OR tgname = 'axm_propagate_draw_unsub' ORDER BY 1`,
			`SELECT 'setting '||key FROM settings WHERE key='axm.block_state_since'`,
		} {
			var part []string
			if err := db.Select(&part, q); err != nil {
				t.Fatal(err)
			}
			out = append(out, part...)
		}
		return out
	}
	beforeObjs := objs()
	if len(beforeObjs) < 12 {
		t.Fatalf("the block state objects are missing: %v", beforeObjs)
	}
	// 42: 26 on the base (with LST-56's .16), and axm_followup_reaches_otherwise, axm_followup_judge,
	// axm_followup_reaction, axm_followup_recipients, axm_followup_to_send and axm_followup_recount
	// (LST-47, .17), three functions for LST-67, seven for LST-65, and for LST-101 (.26) axm_pinned_members and the three trigger functions that drop picks.
	// LST-117 (.29) adds axm_block_cleanup and axm_block_trash_subscription and drops axm_unsubscribe_blocked_email: 47.
	if len(before) != 47 {
		t.Fatalf("expected 47 axm functions, got %d", len(before))
	}
	db.MustExec(`DROP TRIGGER axm_drop_list_picks ON lists; DROP TRIGGER axm_drop_subscriber_picks ON subscribers;
		DROP TRIGGER axm_drop_trashed_list_picks ON axm_deleted_lists;
		DROP FUNCTION axm_drop_picks_of_lists(); DROP FUNCTION axm_drop_picks_of_subscribers(); DROP FUNCTION axm_drop_picks_of_trashed_lists();
		DROP FUNCTION axm_pinned_members(INT, INT, INT, INT); DROP TABLE axm_deleted_list_picks; DROP TABLE axm_dynamic_picks`)
	db.MustExec(`DROP TRIGGER axm_count_removed_campaign_sends ON axm_campaign_sends;
		DROP TRIGGER axm_lock_send_campaigns_on_subscriber_delete ON subscribers;
		DROP FUNCTION axm_count_removed_campaign_sends();
		DROP FUNCTION axm_lock_send_campaigns_on_subscriber_delete();
		DROP TABLE axm_campaign_expired_sends`)
	// Simulate official schema, then upgrade twice. The list draw objects (.7) go first: the
	// official schema has none, and they use the functions dropped below.
	db.MustExec(`DROP TRIGGER axm_recent_sends_removed ON axm_campaign_sends; DROP FUNCTION axm_count_removed_recent_sends();
		DROP FUNCTION axm_recent_campaign_sent_ids(INT);
		DROP TRIGGER axm_recent_holds_removed ON axm_campaign_recent_holds; DROP FUNCTION axm_count_removed_recent_holds();
		DROP TRIGGER axm_recent_holds_finished ON campaigns; DROP FUNCTION axm_snapshot_recent_holds();
		DROP TABLE axm_campaign_recent_holds; DROP FUNCTION axm_recent_received(INT, INT[]); DROP FUNCTION axm_recent_rule_on(INT);
		DROP TRIGGER axm_seed_recent_hold_lanes ON campaigns; DROP FUNCTION axm_seed_recent_hold_lanes();
		DROP TABLE axm_campaign_recent_hold_lanes; DROP INDEX idx_axm_subscriber_lists_list_sub;
		DROP FUNCTION axm_recent_exclusion(INT[], INT, TEXT, INT[], INT);
		DROP FUNCTION axm_campaign_audience(INT[]); DROP TABLE axm_campaign_recent_rules`)
	db.MustExec(`DROP TRIGGER axm_suppress_changed_email ON subscribers; DROP FUNCTION axm_suppress_changed_email();
		DROP TRIGGER axm_suppress_new_subscriber ON subscribers; DROP TRIGGER axm_track_blocklist_ins ON subscribers; DROP TRIGGER axm_track_blocklist_upd ON subscribers;
		DROP TRIGGER axm_keep_blocklist ON subscribers; DROP TRIGGER axm_block_subscription ON subscriber_lists; DROP TRIGGER axm_block_subscription_ins ON subscriber_lists;
		DROP FUNCTION axm_suppress_new_subscriber(); DROP FUNCTION axm_track_blocklist(); DROP FUNCTION axm_keep_blocklist();
		DROP FUNCTION axm_block_subscription(); DROP TABLE axm_suppressed_emails; DROP FUNCTION axm_email_hash(TEXT)`)
	db.MustExec(`DROP TABLE axm_audit_log; DROP TABLE axm_deleted_list_subs; DROP TABLE axm_deleted_lists`)
	db.MustExec(`DROP TRIGGER axm_team_lists_sync ON lists; DROP TRIGGER axm_team_role_sync ON roles;
		DROP FUNCTION axm_team_lists_trigger(); DROP FUNCTION axm_team_role_trigger(); DROP FUNCTION axm_sync_team_lists(INT, INT);
		DROP INDEX idx_roles_axm_team_tag; ALTER TABLE roles DROP COLUMN axm_team_user_role_id; ALTER TABLE roles DROP COLUMN axm_team_tag`)
	db.MustExec(`DROP TRIGGER axm_propagate_draw_unsub ON subscriber_lists; DROP TRIGGER axm_keep_draw_campaigns ON lists; DROP TRIGGER axm_guard_exclude_list_delete ON lists;
		DROP TABLE axm_list_draw_campaigns; DROP TABLE axm_list_draws;
		DROP FUNCTION axm_propagate_draw_unsub(); DROP FUNCTION axm_keep_draw_campaigns(); DROP FUNCTION axm_guard_exclude_list_delete();
		DROP FUNCTION axm_draw_candidates(INT, TEXT, INT); DROP FUNCTION axm_list_target(INT)`)
	// LST-117 (.29): the block state objects. The trash table is gone already; the columns of subscriber_lists
	// go with the triggers and the constraint that use them.
	db.MustExec(`DROP TRIGGER axm_block_cleanup_ins ON subscribers; DROP TRIGGER axm_block_cleanup_upd ON subscribers;
		DROP FUNCTION axm_block_cleanup(); DROP FUNCTION axm_block_trash_subscription();
		ALTER TABLE subscriber_lists DROP COLUMN axm_inactive_by_block CASCADE, DROP COLUMN axm_block_prev_status CASCADE;
		DELETE FROM settings WHERE key='axm.block_state_since'`)
	db.MustExec(`DROP TRIGGER axm_guard_dynamic_subscription ON subscriber_lists; ALTER TABLE lists DROP COLUMN axm_filter CASCADE;
		DROP FUNCTION axm_dynamic_list_members(INT, INT, INT, INT); DROP FUNCTION axm_filter_members_unlimited(JSONB, INT, INT, INT);
		DROP FUNCTION axm_filter_members(JSONB, INT, INT, INT, INT);
		DROP FUNCTION axm_filter_match(JSONB, JSONB); DROP FUNCTION axm_to_number(JSONB); DROP FUNCTION axm_guard_dynamic_subscription()`)
	for i := 0; i < 2; i++ {
		if err := migrations.V6_2_1_axm_3(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_4(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_7(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_8(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_9(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_10(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_11(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_13(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_18(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_19(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_20(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_21(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_22(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_23(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_24(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_25(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_26(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_27(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_28(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if err := migrations.V6_2_1_axm_29(db, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(before, defs()) {
		t.Fatal("function definitions differ after migration")
	}
	if got := objs(); !reflect.DeepEqual(beforeObjs, got) {
		t.Fatalf("block state objects differ after migration\nfresh:    %v\nmigrated: %v", beforeObjs, got)
	}
	var n int
	db.Get(&n, `SELECT COUNT(*) FROM pg_trigger WHERE tgrelid='subscriber_lists'::regclass AND tgname='axm_guard_dynamic_subscription'`)
	if n != 1 {
		t.Fatal(n)
	}
}

// schema.sql starts with DROP statements. A public relation with the same name
// must survive installation into the isolated test schema.
func TestDynamicDBPreservesPublic(t *testing.T) {
	dsn := os.Getenv("AXM_TEST_DB_URL")
	if dsn == "" {
		t.Skip("AXM_TEST_DB_URL not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var exists bool
	if err := db.Get(&exists, `SELECT to_regclass('public.subscribers') IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	if !exists {
		db.MustExec(`CREATE TABLE public.subscribers(axm_sentinel BOOLEAN)`)
		t.Cleanup(func() {
			cleanup, err := sqlx.Connect("postgres", dsn)
			if err == nil {
				cleanup.Exec(`DROP TABLE public.subscribers`)
				cleanup.Close()
			}
		})
	}
	var before int64
	db.Get(&before, `SELECT 'public.subscribers'::regclass::oid`)
	dynamicTestDB(t)
	var after int64
	if err := db.Get(&after, `SELECT 'public.subscribers'::regclass::oid`); err != nil || before != after {
		t.Fatalf("public relation changed: %d -> %d (%v)", before, after, err)
	}
}

// axm.30: ne·in·not_in. 값이 없거나 스칼라가 아니면 「같지 않음」「어느 것도 아님」에 든다.
func TestDynamicDBNeInOperators(t *testing.T) {
	db, _, _ := dynamicTestDB(t)
	cases := []struct {
		attrs, cond string
		want        bool
	}{
		{`{"c":"KR"}`, `{"key":"c","op":"ne","value":"US"}`, true},
		{`{"c":"US"}`, `{"key":"c","op":"ne","value":"US"}`, false},
		{`{}`, `{"key":"c","op":"ne","value":"US"}`, true},
		{`{"c":"KR"}`, `{"key":"c","op":"in","values":["KR","JP"]}`, true},
		{`{"c":"US"}`, `{"key":"c","op":"in","values":["KR","JP"]}`, false},
		{`{}`, `{"key":"c","op":"in","values":["KR"]}`, false},
		{`{"c":12}`, `{"key":"c","op":"in","values":["12"]}`, true},
		{`{"c":"US"}`, `{"key":"c","op":"not_in","values":["KR","JP"]}`, true},
		{`{"c":"KR"}`, `{"key":"c","op":"not_in","values":["KR","JP"]}`, false},
		{`{"c":["KR"]}`, `{"key":"c","op":"not_in","values":["KR"]}`, true},
		{`{"c":"KR"}`, `{"key":"c","op":"in","values":"KR"}`, false},
	}
	for i, tc := range cases {
		var got bool
		f := `{"version":1,"match":"all","conditions":[` + tc.cond + `]}`
		if err := db.Get(&got, `SELECT axm_filter_match($1::jsonb,$2::jsonb)`, tc.attrs, f); err != nil {
			t.Fatal(i, err)
		}
		if got != tc.want {
			t.Errorf("%d %s %s: got %v", i, tc.attrs, tc.cond, got)
		}
	}
}
