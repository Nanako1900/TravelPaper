package catalog_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/itinerary"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/payments"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

const (
	first  = "2026-12-28"
	second = "2026-12-29"
)

type trip struct {
	*testkit.Fixture
	me, peer core.Actor
	files    attachments.Transfer
}

func newTrip() *trip {
	f := testkit.New()
	files := testFiles(f)
	f.Now = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	for _, register := range []func(*changes.Engine){
		members.Register, books.Register, days.Register, itinerary.Register, legs.Register, bookings.Register,
		expenses.Register, payments.Register, book.Register, history.Register, attachments.Register,
	} {
		register(f.Engine)
	}
	d := bookInput()
	d["archived"] = false
	f.Seed("book", f.BookID, d)
	me := core.Actor{Via: core.MCP, UserID: f.Actor.UserID, MemberID: f.Actor.MemberID, AIConnectionID: core.NewID(),
		Connection: &core.Connection{BookIDs: []string{f.BookID}, Write: true, ClientName: "mock"},
		Account:    &core.User{ID: f.Actor.UserID, DisplayName: "阿树"},
	}
	peer := core.Actor{Via: core.MCP, UserID: core.NewID(), MemberID: core.NewID(), AIConnectionID: core.NewID(),
		Connection: &core.Connection{BookIDs: []string{f.BookID}, Write: true, ClientName: "mock"}}
	f.Seed("member", peer.MemberID, core.Data{"name": "小禾", "status": "active", "_user_id": peer.UserID, "order": 2, "color": 1})
	return &trip{f, me, peer, files}
}

func bookInput() core.Data {
	return core.Data{"title": "示例之旅", "start_date": first, "end_date": second, "local_currency": "JPY", "settle_currency": "JPY", "timezone": "Asia/Tokyo"}
}
func cost(amount any) core.Data                { return core.Data{"amount": amount, "currency": "JPY"} }
func addItem() core.Data                       { return core.Data{"date": first, "title": "雾川"} }
func op(name string, args core.Data) core.Data { return core.Data{"tool": name, "arguments": args} }
func ops(entries ...core.Data) core.Data       { return core.Data{"ops": entries} }
func (f *trip) args(name string, d core.Data) core.Data {
	out := core.Data{}
	if name != "get_rules" && name != "list_books" && name != "create_book" {
		out["book_id"] = f.BookID
	}
	maps.Copy(out, d)
	return out
}

func (f *trip) call(t *testing.T, actor core.Actor, name string, args core.Data, status int) changes.Result {
	t.Helper()
	res, err := catalog.Call(t.Context(), f.Engine, f.files, actor, name, f.args(name, args))
	if err != nil || res.Status != status || res.Body == nil {
		problem, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s = %#v, %v (%#v), want %d", name, res, err, problem, status)
	}
	if readTools[name] {
		if res.GroupID != "" || name != "get_rules" && name != "list_books" && f.Last.Write {
			t.Fatalf("%s wrote a change", name)
		}
	} else {
		g := f.Image.Groups[res.GroupID]
		if g == nil || g.UserID != actor.UserID || g.Via != core.MCP || g.ConnectionID != actor.AIConnectionID {
			t.Fatalf("unattributed %s %#v", name, res)
		}
	}
	return res.Result
}

func (f *trip) ok(t *testing.T, name string, args core.Data, status int) core.Data {
	t.Helper()
	return body(f.call(t, f.me, name, args, status))
}

func body(res changes.Result) core.Data { return core.Object(core.Clone[any](res.Body)) }
func rows(t *testing.T, d core.Data, key string, count int) []core.Data {
	t.Helper()
	values, ok := d[key].([]any)
	if !ok || len(values) != count {
		t.Fatalf("%s = %#v, want %d rows", key, d[key], count)
	}
	out := make([]core.Data, len(values))
	for i, v := range values {
		out[i] = core.Object(v)
		if out[i] == nil {
			t.Fatalf("%s[%d] = %#v", key, i, v)
		}
	}
	return out
}

func number(t *testing.T, d core.Data, key string, want int64) {
	t.Helper()
	if n, ok := core.Int64(d[key]); !ok || n != want {
		t.Fatalf("%s = %#v, want %d", key, d[key], want)
	}
}

func (f *trip) refused(t *testing.T, actor core.Actor, name string, args core.Data, want core.Code) core.Error {
	t.Helper()
	before := f.Image
	res, err := catalog.Call(t.Context(), f.Engine, f.files, actor, name, f.args(name, args))
	problem, ok := errors.AsType[*core.Error](err)
	if !ok || problem.Code != want || res.Result != (changes.Result{}) || res.Pages != nil || before != f.Image {
		t.Fatalf("%s = %#v, %v (%#v), want %s and no commit", name, res, err, problem, want)
	}
	return *problem
}

var readTools = map[string]bool{
	"check_book": true,
	"get_rules":  true, "list_books": true, "get_book": true, "get_day": true, "list_bookings": true, "list_expenses": true,
	"get_album":    true,
	"get_balances": true, "list_tax_refunds": true, "list_pages": true, "get_page": true, "get_activity": true,
	"search": true, "list_snapshots": true, "compare_versions": true, "get_attachment": true, "list_inbox": true,
}

func (f *trip) examples() map[string]core.Data {
	id := core.NewID()
	return map[string]core.Data{
		"check_book": {}, "reorder_day": {"date": first, "items": []any{core.Data{"item_id": id, "version": 1}}},
		"get_album": {}, "use_album_photo": {"photo_id": id, "target": target("item", id), "version": 1},
		"list_books": {}, "get_book": {}, "get_day": {"date": first}, "get_balances": {}, "get_rules": {"country": "jp"},
		"list_bookings": {}, "list_expenses": {}, "list_tax_refunds": {}, "list_pages": {}, "get_page": {"page_id": id},
		"get_activity": {}, "search": {"query": "雾川"}, "list_snapshots": {}, "compare_versions": {"from": id},
		"list_inbox": {}, "get_attachment": {"attachment_id": id}, "attach_file": fileInput(), "add_photo": photoInput(),
		"file_inbox_item": {"attachment_id": id, "version": 1, "target": target("expense", id)},
		"remove_photo":    {"attachment_id": id, "version": 1},
		"add_item":        addItem(), "set_place": {"item_id": id, "version": 1, "name": "星原"},
		"add_candidate":    {"item_id": id, "version": 1, "name": "小禾"},
		"update_candidate": {"item_id": id, "version": 1, "candidate_id": id, "name": "小禾"},
		"remove_candidate": {"item_id": id, "version": 1, "candidate_id": id},
		"choose_candidate": {"item_id": id, "version": 1, "candidate_id": id},
		"update_item":      {"item_id": id, "version": 1, "note": "星原"}, "move_item": {"item_id": id, "version": 1, "date": second},
		"remove_item": {"item_id": id, "version": 1}, "set_leg": {"date": first, "to_item_id": id, "mode": "walk"},
		"set_day": {"date": first, "version": 0, "city": "雾川"}, "upsert_booking": {"title": "星原"},
		"add_expense": {"amount": cost(10)}, "update_expense": {"expense_id": id, "version": 1, "description": "星原"},
		"remove_expense": {"expense_id": id, "version": 1}, "set_tax_refund": {"expense_id": id, "version": 1, "tax_refund": nil},
		"set_rate": {"currency": "CNY", "rate": "2.0"}, "mark_transfer_sent": {"to_member_id": f.peer.MemberID, "amount": cost(10)},
		"upsert_page": {"title": "星原", "body_md": "雾川"}, "write_journal": {"date": first, "body_md": "星原"},
		"create_book": bookInput(), "apply_changes": ops(op("add_item", addItem())), "describe_change": {"summary": "雾川"},
		"undo_change": {"change_set_id": id}, "create_snapshot": {"name": "星原"}, "restore_change": {"change_set_id": id},
	}
}

func TestDiscoveryMatchesContractAndIsDetached(t *testing.T) {
	f := newTrip()
	names := slices.Sorted(maps.Keys(f.examples()))
	for _, canCreate := range []bool{false, true} {
		got := []string{}
		for _, tool := range catalog.Tools(canCreate) {
			if tool.ReadOnly != readTools[tool.Name] || tool.ReadOnly && tool.Destructive || tool.Description == "" || tool.Input["type"] != "object" || catalog.HumanOnly(tool.Name) {
				t.Fatalf("bad tool %s", tool.Name)
			}
			switch tool.Name {
			case "remove_item", "remove_expense", "remove_photo", "file_inbox_item", "undo_change", "restore_change", "apply_changes", "reorder_day", "update_candidate", "remove_candidate", "choose_candidate":
				if !tool.Destructive {
					t.Error("missing destructive hint", tool.Name)
				}
			}
			if tool.Name == "apply_changes" && (!strings.Contains(tool.Description, "entire itinerary") || !strings.Contains(tool.Description, "held")) {
				t.Error("missing batch guidance")
			}
			got = append(got, tool.Name)
			delete(tool.Input, "type")
		}
		want := slices.Clone(names)
		if !canCreate {
			want = slices.DeleteFunc(want, func(name string) bool { return name == "create_book" })
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestEveryBookToolEnforcesMembershipScopeAndWriteAccess(t *testing.T) {
	f := newTrip()
	outsider := newTrip().me
	outsider.Connection.BookIDs = append(outsider.Connection.BookIDs, f.BookID)
	outsider.MemberID = f.me.MemberID
	unselected := core.Clone(f.me)
	unselected.Connection.BookIDs = []string{core.NewID()}
	reader := core.Clone(f.me)
	reader.Connection.Write = false
	reader.Connection.CanCreateBooks = true
	for name, args := range f.examples() {
		t.Run(name, func(t *testing.T) {
			wrong := maps.Clone(args)
			wrong["actor"] = f.me.UserID
			f.refused(t, f.me, name, wrong, core.InvalidRequest)
			f.refused(t, f.Actor, name, args, core.Unauthenticated)
			if !readTools[name] {
				f.refused(t, reader, name, args, core.Forbidden)
			}
			if name != "list_books" && name != "get_rules" && name != "create_book" {
				f.refused(t, outsider, name, args, core.NotFound)
				f.refused(t, unselected, name, args, core.NotFound)
				absent := maps.Clone(args)
				absent["book_id"] = core.NewID()
				f.refused(t, f.me, name, absent, core.NotFound)
			}
		})
	}
	for _, actor := range []core.Actor{outsider, unselected} {
		rows(t, body(f.call(t, actor, "list_books", nil, 200)), "items", 0)
	}
	rows(t, body(f.call(t, reader, "list_books", nil, 200)), "items", 1)
}

func TestHumanOnlyDirectAndBatched(t *testing.T) {
	f := newTrip()
	for _, name := range strings.Fields(`
		confirm_transfer confirmTransfer mark_transfer_received cancel_transfer
		set_final set_final_snapshot setFinalSnapshot restore_snapshot restoreSnapshot
		invite_member setInvite create_invite close_invite accept_invite get_invite
		create_share_link revoke_share_link getShare setShare
		remove_member request_member_removal approve_member_removal cancel_member_removal
		delete_book request_book_deletion approve_book_deletion cancel_book_deletion
		connect_ai disconnect_ai list_ai_connections patch_ai_connection delete_ai_connection
		manage_ai_connections create_ai_connection update_ai_connection
		confirm_change_set discard_change_set confirmChangeSet discardChangeSet
	`) {
		if !catalog.HumanOnly(name) {
			t.Errorf("missing human-only operation %s", name)
		}
		f.refused(t, f.me, name, nil, core.HumanOnly)
		f.refused(t, f.me, "apply_changes", ops(op("add_item", addItem()), op(name, core.Data{})), core.HumanOnly)
	}
	for name, args := range map[string]core.Data{
		"restore_change":     {"from": core.NewID(), "scopes": []string{"pages"}},
		"mark_transfer_sent": {"to_member_id": f.peer.MemberID, "amount": cost(10), "status": "confirmed"},
		"create_snapshot":    {"name": "雾川", "kind": "final"},
	} {
		f.refused(t, f.me, name, args, core.HumanOnly)
		f.refused(t, f.me, "apply_changes", ops(op(name, args)), core.HumanOnly)
	}
}

func TestExactIntegersAndBoundedArguments(t *testing.T) {
	f := newTrip()
	for _, amount := range []any{0, -1, 1.0, 1.2, "10", json.Number("10.00"), json.Number("1e1"), json.Number("9007199254740992"), json.Number("99999999999999999999999")} {
		d := core.Data{"amount": cost(amount)}
		f.refused(t, f.me, "add_expense", d, core.InvalidRequest)
		f.refused(t, f.me, "apply_changes", ops(op("add_expense", d)), core.InvalidRequest)
	}
	out := f.ok(t, "add_expense", core.Data{"amount": cost(json.Number("9007199254740991"))}, 201)
	number(t, core.Object(out["amount"]), "amount", 9007199254740991)
	for _, bad := range []any{nil, 0, -1, 101, "1", json.Number("1.0")} {
		f.refused(t, f.me, "list_books", core.Data{"limit": bad}, core.InvalidRequest)
	}
	for _, query := range []string{"", "  ", "\x00", strings.Repeat("雾", 201)} {
		f.refused(t, f.me, "search", core.Data{"query": query}, core.InvalidRequest)
	}
}
