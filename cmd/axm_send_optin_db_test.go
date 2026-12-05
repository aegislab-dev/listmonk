package main

import (
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// LST-111: the e-mail that asks a subscriber to confirm carries a link for every list it names,
// and a hook given no list names all of the subscriber's lists. A user who may not manage all
// lists sends it for the lists they manage only, by hand (the "send opt-in" action) and when they
// save a subscriber.

// optinMails is what the confirmation hook was given, and what the real hook would have put in
// the mail: it runs the real hook's own query with the lists it was given.
type optinMails struct {
	calls [][]int
	mails [][]string // list names of each mail that would have gone out
}

func (m *optinMails) reset() { m.calls, m.mails = nil, nil }

// names is the list names of every mail, sorted, one string for the whole run.
func (m *optinMails) names() string {
	var all []string
	for _, n := range m.mails {
		all = append(all, strings.Join(n, "+"))
	}
	return strings.Join(all, " | ")
}

// optinEnv is the boundary database with A1 and B1 on double opt-in, and the recording hook in the
// manual send and in the core's save.
type optinEnv struct {
	*countEnv
	rec *optinMails
	x   int // unconfirmed on A1 and on B1
}

func newOptinEnv(t *testing.T) *optinEnv {
	e := &optinEnv{countEnv: newCountEnv(t), rec: &optinMails{}}
	e.db.MustExec(`UPDATE lists SET optin = 'double' WHERE id IN ($1, $2)`, e.aList, e.bList)
	e.x = e.person("x", e.aList, "unconfirmed", e.bList, "unconfirmed")

	hook := func(sub models.Subscriber, listIDs []int) (int, error) {
		var lists []models.List
		if err := e.q.GetSubscriberLists.Select(&lists, sub.ID, nil, pq.Array(listIDs), nil,
			models.SubscriptionStatusUnconfirmed, models.ListOptinDouble); err != nil {
			return 0, err
		}
		e.rec.calls = append(e.rec.calls, listIDs)
		if len(lists) == 0 {
			return 0, nil
		}
		names := []string{}
		for _, l := range lists {
			names = append(names, l.Name)
		}
		sort.Strings(names)
		e.rec.mails = append(e.rec.mails, names)
		return len(lists), nil
	}
	e.a.fnOptinNotify = hook
	e.a.core = core.New(&core.Opt{DB: e.db, Queries: e.q, Log: log.New(io.Discard, "", 0), I18n: e.a.i18n,
		Constants: core.Constants{SendOptinConfirmation: true}}, &core.Hooks{SendOptinConfirmation: hook})
	return e
}

func (e *optinEnv) wantMails(what, want string) {
	e.t.Helper()
	if got := e.rec.names(); got != want {
		e.t.Errorf("%s: mails [%s], want [%s] (hook calls %v)", what, got, want, e.rec.calls)
	}
}

// A user who manages some lists sends the confirmation for those lists only.
func TestSendOptinOwnListsOnly(t *testing.T) {
	e := newOptinEnv(t)

	// A1: the member's own list is in the mail, B1 of the other team is not.
	code, _ := e.call(e.a.SubscriberSendOptin, e.memberU, "POST", "/x", itoa(e.x), "")
	if code != http.StatusOK {
		t.Fatalf("member: %d", code)
	}
	e.wantMails("member", "A1")

	// A user who manages all lists sends for every list, as before.
	e.rec.reset()
	if code, _ := e.call(e.a.SubscriberSendOptin, e.adminU, "POST", "/x", itoa(e.x), ""); code != http.StatusOK {
		t.Fatalf("admin: %d", code)
	}
	e.wantMails("admin", "A1+B1")

	// The member's list is confirmed already: nothing to send, though B1 is still open.
	e.rec.reset()
	e.db.MustExec(`UPDATE subscriber_lists SET status = 'confirmed' WHERE subscriber_id = $1 AND list_id = $2`, e.x, e.aList)
	if code, _ := e.call(e.a.SubscriberSendOptin, e.memberU, "POST", "/x", itoa(e.x), ""); code != http.StatusOK {
		t.Fatalf("member, own list confirmed: %d", code)
	}
	e.wantMails("member, own list confirmed", "")
}

// A user who may only read the subscriber's lists, or who has no list of the subscriber, sends nothing.
func TestSendOptinWithoutManageIsRefused(t *testing.T) {
	e := newOptinEnv(t)

	// Read access to A1 and nothing else.
	var role int
	e.get(&role, `INSERT INTO roles(type,name) VALUES('list','Reader') RETURNING id`)
	e.db.MustExec(`INSERT INTO roles(parent_id,list_id,type,permissions) VALUES($1,$2,'list','{list:get}')`, role, e.aList)
	var uid int
	e.get(&uid, `INSERT INTO users(username,email,name,user_role_id,list_role_id,status,type) VALUES('reader','reader@example.invalid','reader',$1,$2,'enabled','user') RETURNING id`, e.memberRole, role)
	if code, _ := e.call(e.a.SubscriberSendOptin, e.as(uid), "POST", "/x", itoa(e.x), ""); code != http.StatusForbidden {
		t.Errorf("reader: %d, want 403", code)
	}
	e.wantMails("reader", "")
	if len(e.rec.calls) != 0 {
		t.Errorf("reader: the hook was called: %v", e.rec.calls)
	}

	// A member whose lists the subscriber is not on is refused as before.
	only := e.person("onlyb", e.bList, "unconfirmed")
	if code, _ := e.call(e.a.SubscriberSendOptin, e.memberU, "POST", "/x", itoa(only), ""); code != http.StatusForbidden {
		t.Errorf("subscriber of the other team: %d, want 403", code)
	}
	if len(e.rec.calls) != 0 {
		t.Errorf("the hook was called: %v", e.rec.calls)
	}
}

// Saving a subscriber confirms for the member's lists only, whatever the request names.
func TestSaveSendsOptinForOwnListsOnly(t *testing.T) {
	e := newOptinEnv(t)
	const noPreconfirm = `"preconfirm_subscriptions": false`

	// A save that names no list: the lists the member manages stand in.
	if code, _ := e.call(e.a.PatchSubscriber, e.memberU, "PATCH", "/x", itoa(e.x), "{}"); code != http.StatusOK {
		t.Fatalf("empty PATCH: %d", code)
	}
	e.wantMails("empty PATCH", "A1")

	e.rec.reset()
	body := e.putBody(e.x, func(m map[string]any) { m["preconfirm_subscriptions"] = false }, e.aList)
	if code, _ := e.call(e.a.UpdateSubscriber, e.memberU, "PUT", "/x", itoa(e.x), body); code != http.StatusOK {
		t.Fatalf("PUT: %d", code)
	}
	e.wantMails("PUT with A1", "A1")

	e.rec.reset()
	if code, _ := e.call(e.a.PatchSubscriber, e.memberU, "PATCH", "/x", itoa(e.x), `{"lists": [`+itoa(e.aList)+`], `+noPreconfirm+`}`); code != http.StatusOK {
		t.Fatalf("PATCH with A1: %d", code)
	}
	e.wantMails("PATCH with A1", "A1")

	// A user who manages all lists keeps what upstream does.
	e.rec.reset()
	if code, _ := e.call(e.a.PatchSubscriber, e.adminU, "PATCH", "/x", itoa(e.x), "{}"); code != http.StatusOK {
		t.Fatalf("admin PATCH: %d", code)
	}
	e.wantMails("admin PATCH", "A1+B1")
}
