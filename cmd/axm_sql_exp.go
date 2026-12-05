package main

import (
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
)

// LST-110: the condition of an advanced search is checked before a request runs with it. These
// are the calls of the five handlers that take one (core.CheckSQLExp says what is checked).

// checkBulkSQLExp checks the condition of a bulk delete or blocklist by query. A user who may
// not manage all lists runs it through the bounded path, which picks the people with the
// export query, so another set of statements is checked. The condition is the one left after
// the "all" flag has cleared it.
func (a *App) checkBulkSQLExp(u auth.User, req subQueryReq, attribExp string, listIDs []int) error {
	kind := core.SQLExpBulkPart
	if all, _ := u.GetPermittedLists(auth.PermTypeManage); all {
		kind = core.SQLExpBulkAll
	}
	return a.core.CheckSQLExp(core.SQLExpCheck{Kind: kind, Exp: req.Query, WithAttrib: attribExp != "",
		Search: req.Search, SubStatus: req.SubscriptionStatus, ListIDs: listIDs})
}
