package books

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

func input() core.Data {
	return core.Data{
		"title": "示例之旅", "start_date": "2026-12-28", "end_date": "2027-01-01",
		"timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY",
	}
}

func fixture() *testkit.Fixture {
	f := testkit.New()
	f.Actor.Account = &core.User{ID: f.Actor.UserID, DisplayName: "阿树"}
	members.Register(f.Engine)
	Register(f.Engine)
	d := input()
	d["archived"], d["cover_photo_id"], d["pending_deletion"] = false, nil, nil
	f.Seed("book", f.BookID, d)
	return f
}

func book(f *testkit.Fixture) core.Record {
	return f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
}

func second(f *testkit.Fixture) changes.Request {
	id := core.NewID()
	m := f.Seed("member", "", core.Data{
		"name": "小禾", "status": "active", "_user_id": id, "order": 2, "color": 1,
		"avatar_url": nil, "pending_removal": nil,
	})
	return changes.Request{Actor: core.Actor{Via: core.Web, UserID: id, MemberID: m.ID}, BookID: f.BookID}
}

func command(f *testkit.Fixture, name string, version int64) changes.Command {
	return changes.Command{Name: name, Target: f.BookID, Version: &version}
}

func update(f *testkit.Fixture, version int64, fields core.Data) changes.Command {
	cmd := command(f, "patchBook", version)
	cmd.Input = fields
	return cmd
}

func write(t *testing.T, f *testkit.Fixture, req changes.Request, cmd changes.Command) changes.Result {
	t.Helper()
	result, err := f.Engine.Execute(t.Context(), req, cmd)
	wantStatus := 200
	if cmd.Name == "createBook" {
		wantStatus = 201
	}
	if err != nil || result.Status != wantStatus || !core.ValidID(result.GroupID) || f.Image.Groups[result.GroupID] == nil {
		t.Fatalf("%s returned %+v, %v", cmd.Name, result, err)
	}
	return result
}

func reject(t *testing.T, f *testkit.Fixture, req changes.Request, cmd changes.Command, want error) {
	t.Helper()
	original := f.Image
	result, err := f.Engine.Execute(t.Context(), req, cmd)
	if got, ok := errors.AsType[*core.Error](err); !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("%s got %#v (%v), want %#v", cmd.Name, got, err, want)
	}
	if f.Image != original || result != (changes.Result{}) {
		t.Fatalf("rejected %s returned data or committed changes", cmd.Name)
	}
}

func TestCreateBindsCreatorAndAddsNamesInOneGroup(t *testing.T) {
	f := fixture()
	d := input()
	d["member_names"] = []any{" 小禾 ", "团团"}
	req := changes.Request{Actor: f.Actor, IdempotencyKey: "sample"}
	cmd := changes.Command{Name: "createBook", Input: d}
	created := write(t, f, req, cmd)
	b := core.Object(created.Body)
	group := f.Image.Groups[created.GroupID]
	if b.String("id") != b.String("book_id") || !core.ValidID(b.String("id")) || b.String("id") == f.BookID ||
		group.BookID != b.String("id") || group.MemberID == f.Actor.MemberID || group.UserID != f.Actor.UserID ||
		b["me"] != group.MemberID || b["updated_by_member_id"] != group.MemberID || group.Summary != nil ||
		len(group.Ops) != 4 || len(b) != 18 || b["cover_photo_id"] != nil || b["archived"] != false ||
		b["pending_deletion"] != nil || b["baseline"] != nil {
		t.Fatalf("unexpected initial book or writer: %+v, %+v", b, group)
	}
	for key, val := range input() {
		if b[key] != val {
			t.Fatalf("%s = %v, want %v", key, b[key], val)
		}
	}
	for i, op := range group.Ops {
		row := op.After
		if row.BookID != group.BookID || row.By != group.MemberID || row.Version != 1 || op.Action != "create" || op.Before != nil {
			t.Fatalf("unexpected creation operation %+v", op)
		}
		if i == 0 {
			if _, ok := row.Data["member_names"]; ok || row.Kind != "book" || row.ID != group.BookID {
				t.Fatalf("invalid stored book: %+v", row)
			}
			continue
		}
		order, _ := core.Int64(row.Data["order"])
		user := []any{nil, f.Actor.UserID, nil, nil}[i]
		if row.Kind != "member" || row.Data["name"] != []string{"", "阿树", "小禾", "团团"}[i] ||
			order != int64(i) || row.Data["_user_id"] != user || row.Data["status"] != "active" || (i == 1) != (row.ID == group.MemberID) {
			t.Fatalf("unexpected member %d: %+v", i, row)
		}
	}
	again := write(t, f, req, cmd)
	if again.GroupID != created.GroupID || !reflect.DeepEqual(core.Object(again.Body), b) || len(f.Image.Groups) != 1 {
		t.Fatal("retry failed to return the original book and group")
	}
}

func TestCompanionBoundsAndAtomicRejection(t *testing.T) {
	f := fixture()
	req := changes.Request{Actor: f.Actor}
	cmd := changes.Command{Name: "createBook", Input: input()}
	for _, names := range []any{nil, []string(nil), []any(nil), "小禾", []any{"小禾", nil}, []any{1}, []any{""}, []string{"小禾", "\xff"}, []string{strings.Repeat("团", 21)}} {
		cmd.Input["member_names"] = names
		reject(t, f, req, cmd, core.Invalid("member_names"))
	}
	for _, names := range [][]string{{"小禾", "小禾"}, {"小禾", " 团团 ", "团团"}} {
		cmd.Input["member_names"] = names
		reject(t, f, req, cmd, core.Rule("member_name_taken"))
	}
	names := []string{"小禾"}
	for i := 1; i <= 10; i++ {
		names = append(names, strings.Repeat("团团", i))
	}
	cmd.Input["member_names"] = core.Clone[any](append(names, "阿树"))
	reject(t, f, req, cmd, core.Invalid("member_names"))
	cmd.Input["member_names"] = names
	cmd.Input["title"] = strings.Repeat("示例之旅", 20)
	created := write(t, f, req, cmd)
	if len(f.Image.Groups[created.GroupID].Ops) != 13 || len(f.Image.Groups) != 1 {
		t.Fatal("expected exactly one new book and twelve members")
	}
}

func TestOpeningBookReservesExplicitNamesBeforeNamingFirstMember(t *testing.T) {
	f := fixture()
	d := input()
	d["member_names"] = []any{" 阿树 ", "阿树·2", "阿树·4"}
	cmd := changes.Command{Name: "createBook", Input: d}
	res := write(t, f, changes.Request{Actor: f.Actor}, cmd)
	g := f.Image.Groups[res.GroupID]
	if len(g.Ops) != 5 || f.Actor.Account.DisplayName != "阿树" {
		t.Fatal("incorrect name count or modified account display name")
	}
	for i, want := range []string{"阿树·3", "阿树", "阿树·2", "阿树·4"} {
		m := g.Ops[i+1].After
		if m.Data["name"] != want || (m.Data["_user_id"] != nil) != (i == 0) || (m.ID == g.MemberID) != (i == 0) {
			t.Fatalf("member %d must be %s with only the first claimed: %+v", i+1, want, m)
		}
	}
}

func TestCreateRequiresProfileAndPermissionAndKeepsAINamesUnclaimed(t *testing.T) {
	f := fixture()
	cmd := changes.Command{Name: "createBook", Input: input()}
	req := changes.Request{Actor: f.Actor}
	req.Actor.Via, req.Actor.AIConnectionID = core.MCP, core.NewID()
	req.Actor.Connection = &core.Connection{Write: true}
	reject(t, f, req, cmd, &core.Error{Code: core.Forbidden})
	req.Actor.Connection.CanCreateBooks = true
	cmd.Input["member_names"] = []string{"小禾"}
	withNames := write(t, f, req, cmd)
	named := f.Image.Groups[withNames.GroupID]
	if len(named.Ops) != 3 || named.Ops[2].After.Kind != "member" ||
		named.Ops[2].After.Data["name"] != "小禾" || named.Ops[2].After.Data["_user_id"] != nil {
		t.Fatal("an unclaimed name must not issue an invitation or bind an account")
	}
	cmd.Input["member_names"] = []string{}
	created := write(t, f, req, cmd)
	g := f.Image.Groups[created.GroupID]
	if len(g.Ops) != 2 || g.Via != core.MCP || g.ConnectionID != req.Actor.AIConnectionID {
		t.Fatalf("unexpected AI book group: %+v", g)
	}
	req.Actor = f.Actor
	req.Actor.Account = nil
	image := f.Image
	if _, err := f.Engine.Execute(t.Context(), req, cmd); !errors.Is(err, fs.ErrInvalid) || f.Image != image {
		t.Fatalf("no profile must fail at member binding: %v", err)
	}
}

func TestBookGateRequiresCurrentMembershipAndVersionForEveryEdit(t *testing.T) {
	f := fixture()
	outsider := changes.Request{BookID: f.BookID, Actor: fixture().Actor}
	outsider.Actor.MemberID = f.Actor.MemberID
	var current core.Data
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		current = v.Render(v.Book())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"patchBook", "archiveBook", "unarchiveBook", "requestBookDeletion", "approveBookDeletion", "cancelBookDeletion"} {
		t.Run(name, func(t *testing.T) {
			cmd := command(f, name, 1)
			if name == "patchBook" {
				cmd.Input = core.Data{"title": "星原"}
			}
			reject(t, f, outsider, cmd, &core.Error{Code: core.NotFound})
			cmd.Target = core.NewID()
			reject(t, f, f.Request(), cmd, &core.Error{Code: core.NotFound})
			cmd.Target = f.BookID
			cmd.Version = nil
			reject(t, f, f.Request(), cmd, core.Invalid("If-Match"))
			cmd.Version = new(int64(2))
			reject(t, f, f.Request(), cmd, &core.Error{Code: core.VersionConflict, Current: current})
			cmd.Version = new(int64(1))
			cmd.Input = core.Data{"archived": false}
			reject(t, f, f.Request(), cmd, core.Invalid("body"))
		})
	}
}
