package core

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestGateRequiresActiveBindingInRequestedBook(t *testing.T) {
	actor := Actor{UserID: NewID(), MemberID: NewID(), Via: Web}
	a := Access{BookID: NewID(), Write: true}
	m := Record{Key: Key{Kind: "member", ID: NewID()}, BookID: a.BookID, Data: Data{"status": "active", "_user_id": actor.UserID}}
	got, err := Authorize(actor, a, []Record{m})
	if err != nil || got.MemberID != m.ID || got.MemberID == actor.MemberID {
		t.Fatalf("binding: %+v %v", got, err)
	}
	now := time.Now()
	for name, mut := range map[string]func(*Record){
		"cross book":    func(r *Record) { r.BookID = NewID() },
		"unclaimed":     func(r *Record) { delete(r.Data, "_user_id") },
		"other account": func(r *Record) { r.Data["_user_id"] = NewID() },
		"removed":       func(r *Record) { r.Data["status"] = "removed" },
		"left":          func(r *Record) { r.Data["status"] = "left" },
		"deleted":       func(r *Record) { r.DeletedAt = &now },
		"wrong entity":  func(r *Record) { r.Kind = "item" },
	} {
		t.Run(name, func(t *testing.T) { r := Clone(m); mut(&r); expectGate(t, actor, a, r, NotFound) })
	}
}

func expectGate(t *testing.T, actor Actor, a Access, m Record, want Code) {
	t.Helper()
	got, err := Authorize(actor, a, []Record{m})
	if want == "" && err == nil && got.UserID == actor.UserID {
		return
	}
	if e, ok := errors.AsType[*Error](err); !ok || e.Code != want || got.UserID != "" {
		t.Fatalf("Authorize returned %v %v, want %s", got, err, want)
	}
}

func TestGateConnectionAndBookRestrictions(t *testing.T) {
	a := Access{BookID: NewID(), Write: true}
	web := Actor{UserID: NewID(), Via: Web}
	ai := Actor{Via: MCP, UserID: web.UserID, AIConnectionID: NewID(), Connection: &Connection{BookIDs: []string{a.BookID}, Write: true}}
	m := Record{Key: Key{Kind: "member", ID: NewID()}, BookID: a.BookID, Data: Data{"_user_id": web.UserID, "status": "active"}}
	expectGate(t, ai, a, m, "")
	for _, tc := range []struct {
		name string
		edit func(*Actor, *Access)
		want Code
	}{
		{"missing connection", func(v *Actor, _ *Access) { v.Connection = nil }, Unauthenticated},
		{"missing connection id", func(v *Actor, _ *Access) { v.AIConnectionID = "" }, Unauthenticated},
		{"no login", func(v *Actor, _ *Access) { v.UserID = "" }, Unauthenticated},
		{"web impersonation", func(v *Actor, _ *Access) { v.Via = Web }, Unauthenticated},
		{"share", func(v *Actor, _ *Access) { v.Via = Share }, Unauthenticated},
		{"not selected", func(v *Actor, _ *Access) { v.Connection.BookIDs = []string{NewID()} }, NotFound},
		{"read only", func(v *Actor, _ *Access) { v.Connection.Write = false }, Forbidden},
		{"human", func(_ *Actor, p *Access) { p.HumanOnly = true }, HumanOnly},
		{"archive", func(_ *Actor, p *Access) { p.Archived = true }, BookArchived},
		{"restore archive", func(_ *Actor, p *Access) { p.Archived = true; p.UndoArchive = true }, ""},
		{"archive read", func(_ *Actor, p *Access) { p.Archived = true; p.Write = false }, ""},
		{"deleted", func(_ *Actor, p *Access) { p.Deleted = true }, NotFound},
		{"create disabled", func(_ *Actor, p *Access) { p.Create = true }, Forbidden},
		{"create allowed", func(v *Actor, p *Access) { p.Create = true; v.Connection.CanCreateBooks = true }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) { v, p := Clone(ai), a; tc.edit(&v, &p); expectGate(t, v, p, m, tc.want) })
	}
	expectGate(t, web, Access{Create: true, Write: true}, Record{}, "")
	expectGate(t, web, Access{BookID: a.BookID, AllowDeleted: true, Deleted: true}, m, "")
}

func TestExactDocumentsAndCanonicalIDs(t *testing.T) {
	id := NewID()
	if !ValidID(id) || ValidID(strings.ToUpper("abcdef00"+id[8:])) || ValidID(id[:14]+"4"+id[15:]) || ValidID(id[:19]+"0"+id[20:]) || ValidID("{"+id+"}") {
		t.Fatal("UUID v7 validation")
	}
	var d Data
	if err := Decode([]byte(`{"obj":{"v":9007199254740993},"ok":true}`), &d); err != nil {
		t.Fatal(err)
	}
	copyData := Clone(d)
	Object(copyData["obj"])["v"] = nil
	if n, ok := Int64(Object(d["obj"])["v"]); !ok || n != 9007199254740993 || !d.Bool("ok") {
		t.Fatal("precision or aliasing")
	}
	for _, val := range []any{json.Number("2.0"), json.Number("1e2"), json.Number("9223372036854775808"), "2", 2.1} {
		if _, ok := Int64(val); ok {
			t.Fatalf("accepted %v", val)
		}
	}
	if err := Decode([]byte("{}{}"), &d); err == nil {
		t.Fatal("second value accepted")
	}
}

func TestDepartureRecoveryBindsOnlyTheLastAccountInTheDeletedWebView(t *testing.T) {
	web := Actor{UserID: NewID(), MemberID: NewID(), Via: Web}
	a := Access{BookID: NewID(), Deleted: true, AllowDeleted: true, RecoveryMemberID: NewID()}
	m := Record{Key: Key{Kind: "member", ID: a.RecoveryMemberID}, BookID: a.BookID, Data: Data{"status": "left", "_user_id": web.UserID}}
	got, err := Authorize(web, a, []Record{m})
	if err != nil || got.MemberID != m.ID {
		t.Fatalf("recovery binding = %v, %v", got, err)
	}
	other := web
	other.UserID = NewID()
	other.MemberID = m.ID
	expectGate(t, other, a, m, NotFound)
	ai := Actor{Via: MCP, UserID: web.UserID, AIConnectionID: NewID(), Connection: &Connection{BookIDs: []string{a.BookID}, Write: true}}
	expectGate(t, ai, a, m, NotFound)
	for _, mut := range []func(*Access){
		func(v *Access) { v.Deleted = false },
		func(v *Access) { v.AllowDeleted = false },
		func(v *Access) { v.RecoveryMemberID = NewID() },
	} {
		b := a
		mut(&b)
		expectGate(t, web, b, m, NotFound)
	}
	m.Data["status"] = "removed"
	expectGate(t, web, a, m, NotFound)
}
func TestDepartureWithdrawalRequiresExactWebWriteAndPrefersActiveMembership(t *testing.T) {
	web := Actor{UserID: NewID(), MemberID: NewID(), Via: Web}
	a := Access{BookID: NewID(), Write: true, WithdrawalMemberID: NewID()}
	m := Record{Key: Key{Kind: "member", ID: a.WithdrawalMemberID}, BookID: a.BookID, Data: Data{"status": "left", "_user_id": web.UserID}}
	check := func(rows []Record, id string) {
		t.Helper()
		got, err := Authorize(web, a, rows)
		if err != nil || got.MemberID != id {
			t.Fatalf("binding = %v, %v, want %s", got, err, id)
		}
	}
	check([]Record{m}, m.ID)
	active := Clone(m)
	active.ID = NewID()
	active.Data["status"] = "active"
	check([]Record{m, active}, active.ID)
	check([]Record{active, m}, active.ID)
	ai := Actor{UserID: web.UserID, Via: MCP, AIConnectionID: NewID(), Connection: &Connection{BookIDs: []string{a.BookID}, Write: true}}
	expectGate(t, ai, a, m, NotFound)
	for _, mut := range []func(*Access){
		func(x *Access) { x.Write = false },
		func(x *Access) { x.Deleted = true; x.AllowDeleted = true },
		func(x *Access) { x.Archived = true; x.UndoArchive = true },
		func(x *Access) { x.WithdrawalMemberID = NewID() },
	} {
		b := a
		mut(&b)
		expectGate(t, web, b, m, NotFound)
	}
	m.Data["status"] = "removed"
	expectGate(t, web, a, m, NotFound)
}
