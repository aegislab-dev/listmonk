package manager

import (
	"slices"
	"strings"
	"testing"

	"github.com/knadh/listmonk/models"
	"gopkg.in/volatiletech/null.v6"
)

func readsManager() *Manager {
	m, _ := trackingManager()
	// The functions of a real manager (default, upper and the others), as New sets them.
	m.tplFuncs = m.makeGnericFuncMap()
	return m
}

func joinPaths(ps [][]string) string {
	var out []string
	for _, p := range ps {
		out = append(out, strings.Join(p, "."))
	}
	return strings.Join(out, ",")
}

// Which attributes a body reads, and which parts cannot be told (LST-127, plan 4-1).
func TestAttribReads(t *testing.T) {
	m := readsManager()
	base := `{{ template "content" . }}`
	for _, tc := range []struct {
		name, base, body string
		keys, guarded    string
		unknown          bool
	}{
		{"simple key", base, `Hi {{ .Subscriber.Attribs.company }}`, "company", "", false},
		{"nested key", base, `{{ .Subscriber.Attribs.address.city }}`, "address.city", "", false},
		{"index", base, `{{ index .Subscriber.Attribs "company" }}`, "company", "", false},
		{"nested index", base, `{{ index .Subscriber.Attribs "address" "city" }}`, "address.city", "", false},
		{"through $", base, `{{ range .Campaign.Tags }}{{ $.Subscriber.Attribs.company }}{{ end }}`, "company", "", false},
		{"name and email are not attributes", base, `{{ .Subscriber.Name }} {{ .Subscriber.Email }}`, "", "", false},
		{"campaign attributes are not the subscriber's", base, `{{ .Campaign.Attribs.edition }}`, "", "", false},
		{"two keys", base, `{{ .Subscriber.Attribs.title }} {{ .Subscriber.Attribs.company }}`, "company,title", "", false},
		{"in the campaign template", `{{ .Subscriber.Attribs.brand }}{{ template "content" . }}`, `x`, "brand", "", false},
		{"through a named template given the message", `{{ define "f" }}{{ .Subscriber.Attribs.owner }}{{ end }}{{ template "content" . }}{{ template "f" . }}`, `x`, "owner", "", false},
		{"in a function call", base, `{{ gt .Subscriber.Attribs.follower 1000.0 }}`, "follower", "", false},
		{"in a nested call", base, `{{ upper (trim .Subscriber.Attribs.company) }}`, "company", "", false},
		{"unsubscribe link takes the message", base, `{{ UnsubscribeURL . }} {{ .Subscriber.Attribs.company }}`, "company", "", false},
		// Guarded.
		{"pipe to default", base, `{{ .Subscriber.Attribs.company | default "고객" }}`, "", "company", false},
		{"default with the value last", base, `{{ default "고객" .Subscriber.Attribs.company }}`, "", "company", false},
		{"or", base, `{{ or .Subscriber.Attribs.company "고객" }}`, "", "company", false},
		{"if on the key", base, `{{ if .Subscriber.Attribs.company }}{{ .Subscriber.Attribs.company }}{{ end }}`, "", "company", false},
		{"with on the key", base, `{{ with .Subscriber.Attribs.company }}{{ . }}{{ end }}`, "", "company", false},
		{"index under default", base, `{{ index .Subscriber.Attribs "company" | default "고객" }}`, "", "company", false},
		{"if on another key guards nothing", base, `{{ if .Subscriber.Attribs.vip }}{{ .Subscriber.Attribs.company }}{{ end }}`, "company", "vip", false},
		{"read guarded and plain", base, `{{ .Subscriber.Attribs.company | default "x" }} {{ .Subscriber.Attribs.company }}`, "company", "", false},
		{"a condition with more than the key", base, `{{ if eq .Subscriber.Attribs.tier "gold" }}x{{ end }}`, "tier", "", false},
		// Cannot be told.
		{"with on the subscriber", base, `{{ with .Subscriber }}{{ .Attribs.company }}{{ end }}`, "", "", true},
		{"with on the attributes", base, `{{ with .Subscriber.Attribs }}{{ .company }}{{ end }}`, "", "", true},
		{"range over the attributes", base, `{{ range $k, $v := .Subscriber.Attribs }}{{ $v }}{{ end }}`, "", "", true},
		{"attributes in a variable", base, `{{ $a := .Subscriber.Attribs }}{{ $a.company }}`, "", "", true},
		{"message in a variable", base, `{{ $m := . }}{{ $m.Subscriber.Attribs.company }}`, "", "", true},
		{"dynamic index", base, `{{ index .Subscriber.Attribs .Campaign.Attribs.key }}`, "", "", true},
		{"attributes given to a function", base, `{{ toJson .Subscriber.Attribs }}`, "", "", true},
		{"subscriber given to a template", `{{ define "f" }}{{ .Attribs.x }}{{ end }}{{ template "content" . }}`, `{{ template "f" .Subscriber }}`, "", "", true},
		{"message printed", base, `{{ . }}`, "", "", true},
		{"message given to a function", base, `{{ toJson . }}`, "", "", true},
		{"subscriber given to a function", base, `{{ toJson .Subscriber }}`, "", "", true},
		{"subscriber printed", base, `{{ .Subscriber }}`, "", "", true},
	} {
		c := models.Campaign{ContentType: models.CampaignContentTypeHTML, Messenger: "email", TemplateBody: tc.base, Body: tc.body, Subject: "Hello"}
		c.UUID = "11111111-2222-3333-4444-555555555555"
		parts, err := m.AttribReads(&c)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		var body *AttribPartReads
		for i := range parts {
			if parts[i].Part == AttribPartBody {
				body = &parts[i]
			}
		}
		if body == nil {
			t.Errorf("%s: no body part in %+v", tc.name, parts)
			continue
		}
		if body.Unknown != tc.unknown || (!tc.unknown && (joinPaths(body.Keys) != tc.keys || joinPaths(body.Guarded) != tc.guarded)) {
			t.Errorf("%s: got keys %q guarded %q unknown %v, want %q %q %v", tc.name, joinPaths(body.Keys), joinPaths(body.Guarded), body.Unknown, tc.keys, tc.guarded, tc.unknown)
		}
	}
}

// Every part is read: the subject, the alternative body (counted as the body), the headers.
func TestAttribReadsParts(t *testing.T) {
	m := readsManager()
	c := models.Campaign{ContentType: models.CampaignContentTypeHTML, Messenger: "email", TemplateBody: `{{ template "content" . }}`,
		Body: `x`, AltBody: null.StringFrom(`{{ .Subscriber.Attribs.city }}`),
		Subject: `{{ .Subscriber.Attribs.company }} 담당자님`,
		Headers: models.Headers{{"X-Owner": `{{ .Subscriber.Attribs.owner }}`}, {"X-Plain": "fixed"}}}
	c.UUID = "11111111-2222-3333-4444-555555555555"
	parts, err := m.AttribReads(&c)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range parts {
		got[p.Part+p.Header] = joinPaths(p.Keys)
	}
	want := map[string]string{"subject": "company", "body": "city", "headerX-Owner": "owner"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q (all %v)", k, got[k], v, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("parts: %v", got)
	}
}

// What gt and upper really do with a missing, null, empty and text value: fixed here because
// the window's wording depends on it (an empty value is not the same as a render error).
func TestRenderErrorsOfValues(t *testing.T) {
	m := readsManager()
	for _, tc := range []struct {
		name, body string
		attribs    models.JSON
		fails      bool
	}{
		{"gt, missing", `{{ if gt .Subscriber.Attribs.follower 1000.0 }}big{{ end }}`, models.JSON{}, true},
		{"gt, null", `{{ if gt .Subscriber.Attribs.follower 1000.0 }}big{{ end }}`, models.JSON{"follower": nil}, true},
		{"gt, empty text", `{{ if gt .Subscriber.Attribs.follower 1000.0 }}big{{ end }}`, models.JSON{"follower": ""}, true},
		{"gt, text 1200", `{{ if gt .Subscriber.Attribs.follower 1000.0 }}big{{ end }}`, models.JSON{"follower": "1200"}, true},
		{"gt, number", `{{ if gt .Subscriber.Attribs.follower 1000.0 }}big{{ end }}`, models.JSON{"follower": 1200.0}, false},
		{"gt with an int, number", `{{ if gt .Subscriber.Attribs.follower 1000 }}big{{ end }}`, models.JSON{"follower": 1200.0}, true},
		{"upper, missing", `{{ upper .Subscriber.Attribs.company }}`, models.JSON{}, true},
		{"upper, null", `{{ upper .Subscriber.Attribs.company }}`, models.JSON{"company": nil}, true},
		{"upper, empty text", `{{ upper .Subscriber.Attribs.company }}`, models.JSON{"company": ""}, false},
		{"upper, blank", `{{ upper .Subscriber.Attribs.company }}`, models.JSON{"company": "  "}, false},
		{"printed, missing", `{{ .Subscriber.Attribs.company }}`, models.JSON{}, false},
		{"nested, parent missing", `{{ .Subscriber.Attribs.address.city }}`, models.JSON{}, false},
		{"nested, parent text", `{{ .Subscriber.Attribs.address.city }}`, models.JSON{"address": "Seoul"}, true},
		{"nested, child missing", `{{ .Subscriber.Attribs.address.city }}`, models.JSON{"address": map[string]any{}}, false},
		{"default, missing", `{{ upper (.Subscriber.Attribs.company | default "x") }}`, models.JSON{}, false},
	} {
		c := models.Campaign{ContentType: models.CampaignContentTypeHTML, Messenger: "email", TemplateBody: `{{ template "content" . }}`, Body: tc.body, Subject: "Hello"}
		c.UUID = "11111111-2222-3333-4444-555555555555"
		sub := models.Subscriber{Email: "a@example.invalid", UUID: dummyUUID, Attribs: tc.attribs}
		_, err := m.checkRender(&c, sub, models.CampaignStatusRunning)
		if (err != nil) != tc.fails {
			t.Errorf("%s: error %v, want failure %v", tc.name, err, tc.fails)
		}
	}
}

func checkCampaign(subject, body string, headers models.Headers) models.Campaign {
	c := models.Campaign{ContentType: models.CampaignContentTypeHTML, Messenger: "email", TemplateBody: `{{ template "content" . }}`,
		Body: body, Subject: subject, Headers: headers}
	c.UUID = "11111111-2222-3333-4444-555555555555"
	return c
}

var bareSub = models.Subscriber{Email: "bare@example.invalid", UUID: "22222222-2222-2222-2222-222222222222", Attribs: models.JSON{}}

func sampleSub(id int, attribs models.JSON) models.Subscriber {
	s := models.Subscriber{Email: "s@example.invalid", UUID: dummyUUID, Attribs: attribs}
	s.ID = id
	return s
}

func TestCheckAttribs(t *testing.T) {
	m := readsManager()
	running := []string{models.CampaignStatusRunning}

	t.Run("subject with no value", func(t *testing.T) {
		c := checkCampaign(`{{ .Subscriber.Attribs.company }} 담당자님`, `x`, nil)
		got, err := m.CheckAttribs(&c, bareSub, []models.Subscriber{sampleSub(1, models.JSON{"company": "ACME"})}, running)
		if err != nil {
			t.Fatal(err)
		}
		if got.NoValue == nil || got.NoValue.Part != AttribPartSubject || got.NoValue.Text != "<no value> 담당자님" ||
			joinPaths(got.NoValue.Keys) != "company" || got.NoValue.Sampled {
			t.Fatalf("no value: %+v", got.NoValue)
		}
		if got.Skip != nil || joinPaths(got.Keys) != "company" {
			t.Fatalf("skip %+v keys %v", got.Skip, got.Keys)
		}
	})

	t.Run("subject with a default", func(t *testing.T) {
		c := checkCampaign(`{{ .Subscriber.Attribs.company | default "고객" }} 담당자님`, `x`, nil)
		got, err := m.CheckAttribs(&c, bareSub, nil, running)
		if err != nil || got.NoValue != nil || len(got.Keys) != 0 || joinPaths(got.Guarded) != "company" {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("header with no value, seen in the sample", func(t *testing.T) {
		c := checkCampaign("Hello", `x`, models.Headers{{"X-Owner": `{{ .Subscriber.Attribs.owner }}`}})
		got, err := m.CheckAttribs(&c, bareSub, []models.Subscriber{sampleSub(1, models.JSON{"owner": nil})}, running)
		if err != nil || got.NoValue == nil || got.NoValue.Part != AttribPartHeader || got.NoValue.Header != "X-Owner" || !got.NoValue.Sampled {
			t.Fatalf("%+v %v", got.NoValue, err)
		}
	})

	t.Run("render error found by taking a key out", func(t *testing.T) {
		c := checkCampaign("Hello", "<p>{{ .Subscriber.Attribs.company }}</p>\n{{ if gt .Subscriber.Attribs.follower 1000.0 }}big{{ end }}", nil)
		sample := []models.Subscriber{
			sampleSub(1, models.JSON{"company": "ACME", "follower": 2000.0}),
			sampleSub(2, models.JSON{"company": "ACME"}),
			sampleSub(3, models.JSON{"company": "ACME", "follower": "1200"}),
		}
		got, err := m.CheckAttribs(&c, bareSub, sample, running)
		if err != nil {
			t.Fatal(err)
		}
		s := got.Skip
		if s == nil || !s.Bare || s.Sampled != 3 || s.Failed != 2 || strings.Join(s.Missing, ".") != "follower" {
			t.Fatalf("skip %+v", s)
		}
		if s.Cause.Part != AttribPartBody || s.Cause.Line != 2 || s.Cause.Func != "gt" {
			t.Fatalf("cause %+v", s.Cause)
		}
	})

	t.Run("nested key given to a function", func(t *testing.T) {
		c := checkCampaign("Hello", `{{ upper .Subscriber.Attribs.address.city }}`, nil)
		got, err := m.CheckAttribs(&c, bareSub, []models.Subscriber{sampleSub(1, models.JSON{"address": map[string]any{"city": "Seoul"}})}, running)
		if err != nil || got.Skip == nil || strings.Join(got.Skip.Missing, ".") != "address" || got.Skip.Failed != 0 ||
			got.Skip.Cause.Func != "upper" || joinPaths(got.Keys) != "address.city" {
			t.Fatalf("%+v %v", got.Skip, err)
		}
	})

	t.Run("no recipient renders: no key named", func(t *testing.T) {
		c := checkCampaign("Hello", `{{ upper .Subscriber.Attribs.company }}`, nil)
		got, err := m.CheckAttribs(&c, bareSub, []models.Subscriber{sampleSub(1, models.JSON{})}, running)
		if err != nil || got.Skip == nil || got.Skip.Missing != nil || got.Skip.Failed != 1 || got.Skip.Cause.Func != "upper" {
			t.Fatalf("%+v %v", got.Skip, err)
		}
	})

	t.Run("error only in the scheduled status", func(t *testing.T) {
		c := checkCampaign("Hello", `{{ if eq .Campaign.Status "scheduled" }}{{ upper .Subscriber.Attribs.company }}{{ end }}`, nil)
		got, err := m.CheckAttribs(&c, bareSub, nil, []string{models.CampaignStatusScheduled, models.CampaignStatusRunning})
		if err != nil || got.Skip == nil || !got.Skip.Bare {
			t.Fatalf("%+v %v", got.Skip, err)
		}
	})

	t.Run("error in the campaign template", func(t *testing.T) {
		c := checkCampaign("Hello", `x`, nil)
		c.TemplateBody = "{{ template \"content\" . }}\n{{ upper .Subscriber.Attribs.brand }}"
		got, err := m.CheckAttribs(&c, bareSub, nil, running)
		if err != nil || got.Skip == nil || got.Skip.Cause.Part != AttribPartTemplate || got.Skip.Cause.Line != 2 {
			t.Fatalf("%+v %v", got.Skip, err)
		}
	})

	t.Run("unknown parts", func(t *testing.T) {
		c := checkCampaign(`{{ with .Subscriber.Attribs }}{{ .company }}{{ end }}`, `{{ .Subscriber.Attribs.city }}`, nil)
		got, err := m.CheckAttribs(&c, bareSub, nil, running)
		if err != nil || !slices.Equal(got.Unknown, []string{AttribPartSubject}) || joinPaths(got.Keys) != "city" {
			t.Fatalf("%+v %v", got, err)
		}
	})

	t.Run("all fine", func(t *testing.T) {
		c := checkCampaign("Hello {{ .Subscriber.Name }}", `{{ .Subscriber.Attribs.city | default "-" }}`, nil)
		got, err := m.CheckAttribs(&c, bareSub, []models.Subscriber{sampleSub(1, models.JSON{"city": "Seoul"})}, running)
		if err != nil || got.Skip != nil || got.NoValue != nil || len(got.Unknown) != 0 {
			t.Fatalf("%+v %v", got, err)
		}
	})
}

// The cause of a render error keeps no value of the subscriber: only where and which function.
func TestCauseOfKeepsNoValues(t *testing.T) {
	m := readsManager()
	c := checkCampaign("Hello", `{{ fail (printf "%s 값" .Subscriber.Email) }}`, nil)
	_, err := m.checkRender(&c, models.Subscriber{Email: "a@b.example", UUID: dummyUUID, Attribs: models.JSON{}}, models.CampaignStatusRunning)
	if err == nil || !strings.Contains(err.Error(), "a@b.example") {
		t.Fatalf("the error should hold the value: %v", err)
	}
	cause := CauseOf(err)
	if cause.Part != AttribPartBody || cause.Func != "fail" || cause.Line != 1 {
		t.Fatalf("%+v", cause)
	}
}
