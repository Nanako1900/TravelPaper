package members

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func newBook() *testkit.Fixture {
	f := testkit.New()
	Register(f.Engine)
	return f
}

func self(f *testkit.Fixture) core.Record {
	return f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}]
}

func companion(f *testkit.Fixture, user any) core.Record {
	return f.Seed("member", "", core.Data{
		"name": "小禾", "_user_id": user, "status": "active", "order": 2, "color": 1,
		"avatar_url": nil, "pending_removal": nil,
	})
}

func rename(r core.Record, name any) changes.Command {
	return changes.Command{Name: "patchMember", Target: r.ID, Version: &r.Version, Input: core.Data{"name": name}}
}

func reject(t *testing.T, f *testkit.Fixture, req changes.Request, cmd changes.Command, want core.Error) {
	t.Helper()
	original := f.Image
	res, err := f.Engine.Execute(t.Context(), req, cmd)
	got, ok := errors.AsType[*core.Error](err)
	if !ok || !reflect.DeepEqual(*got, want) {
		t.Fatalf("error = %+v (%v), want %+v", got, err, want)
	}
	if original != f.Image || res != (changes.Result{}) {
		t.Fatal("rejected patch returned content or committed a transaction")
	}
}

func TestRenameSelfPreservesFullImagesButReturnsOnlyContractFields(t *testing.T) {
	f := newBook()
	other := companion(f, core.NewID())
	r := self(f)
	r.Data["avatar_url"] = "https://example.org/avatar"
	r.Data["user_id"] = f.Actor.UserID
	r.Data["claimed"] = false
	r.Data["pending_removal"] = core.Data{
		"requested_by_member_id": other.ID, "requested_at": "2026-12-19T02:00:00Z", "_user_id": other.Data["_user_id"],
	}
	before := core.Clone(r)
	cmd := rename(r, " \u3000团团\u00a0")
	res, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	g := f.Image.Groups[res.GroupID]
	if res.Status != 200 || !core.ValidID(res.GroupID) || g == nil || len(g.Ops) != 1 ||
		g.Summary != nil || g.Status != "applied" || g.Via != core.Web || g.MemberID != r.ID {
		t.Fatalf("expected one applied web operation, got %+v", g)
	}
	after := core.Clone(before)
	after.Data["name"] = "团团"
	after.Version, after.UpdatedAt, after.By = 2, f.Last.Now, r.ID
	op := g.Ops[0]
	if op.Action != "update" || !reflect.DeepEqual(op.Before, &before) ||
		!reflect.DeepEqual(op.After, after) || !reflect.DeepEqual(f.Image.Records[r.Key], after) {
		t.Fatal("incorrect member update, before image or after image")
	}
	fields := []core.Data{{"name": "name", "before": "阿树", "after": "团团"}}
	if !reflect.DeepEqual(op.Fields, fields) {
		t.Fatalf("changed fields = %+v", op.Fields)
	}
	want := core.Clone(core.Data{
		"id": r.ID, "book_id": f.BookID, "version": 2, "created_at": r.CreatedAt,
		"updated_at": f.Last.Now, "updated_by_member_id": r.ID,
		"name": "团团", "claimed": true, "status": "active", "order": 1, "color": 0,
		"avatar_url":      "https://example.org/avatar",
		"pending_removal": core.Data{"requested_by_member_id": other.ID, "requested_at": "2026-12-19T02:00:00Z"},
	})
	if !reflect.DeepEqual(res.Body, want) {
		t.Fatalf("member projection = %+v, want %+v", res.Body, want)
	}
	reject(t, f, f.Request(), cmd, core.Error{Code: core.VersionConflict, Current: want})
}

func TestUnclaimedRenameConflictIdentifiesOtherEditor(t *testing.T) {
	f := newBook()
	other := companion(f, core.NewID())
	r := f.Seed("member", "", core.Data{
		"name": "团团", "status": "active", "order": 3, "color": 2,
		"_user_id": nil, "avatar_url": nil, "pending_removal": nil,
	})
	req := f.Request()
	req.Actor.UserID = other.Data.String("_user_id")
	cmd := rename(r, " \u3000"+strings.Repeat("团", 20)+"\u00a0 ")
	res, err := f.Engine.Execute(t.Context(), req, cmd)
	if err != nil {
		t.Fatal(err)
	}
	want := core.Clone(core.Data{
		"id": r.ID, "book_id": f.BookID, "version": 2, "created_at": r.CreatedAt,
		"updated_at": f.Last.Now, "updated_by_member_id": other.ID,
		"name": strings.Repeat("团", 20), "claimed": false, "status": "active", "order": 3,
		"color": 2, "avatar_url": nil, "pending_removal": nil,
	})
	if !reflect.DeepEqual(res.Body, want) || f.Image.Records[r.Key].By != other.ID {
		t.Fatalf("unclaimed member = %+v, want %+v", res.Body, want)
	}
	reject(t, f, f.Request(), rename(r, "团团"), core.Error{Code: core.VersionConflict, Current: want})
}

func TestMemberNamesPreserveEmojiAndNonBidiFormats(t *testing.T) {
	for _, name := range []string{
		"小禾❤️", "团团👩‍🚀", "小\u200c禾", "团\u2060团", "\ufeff小禾", "团\u034f团",
		"小\U000e0001禾", "团\u180b团", "小禾\U000e0100", "团\u3164团", "团\U000e0fff团",
	} {
		if got, err := Name("　" + name + " "); err != nil || got != name {
			t.Errorf("Name(%q) = %q, %v", name, got, err)
		}
	}
}

func TestMemberNameRequiresVisibleContent(t *testing.T) {
	for _, name := range []string{
		"\u3164", "\ufe0f", "\u200d", "\u200c", "\u034f", "\u2060", "\ufeff", "\U000e0061",
		"\u00ad", "\u115f", "\u1160", "\uffa0", "\u17b4", "\u180b", "\u2065", "\ufff8", "\U000e0100",
		" \u3000\u3164\u200c \ufe0f\u200d\u00a0\U000e0fff ",
	} {
		if got, err := Name(name); got != "" || !reflect.DeepEqual(err, core.Invalid("name")) {
			t.Errorf("Name(%q) accepted an invisible label or returned the wrong error", name)
		}
	}
}

func TestMemberNameCollisionChecksBothLabelsWithoutRewritingThem(t *testing.T) {
	for _, separator := range []string{"\u200c", "\u2060", "\ufeff", "\u034f", "\U000e0000", "\U000e0001", "\U000e0061", "\U000e007f"} {
		variant := "小" + separator + "禾"
		f := newBook()
		other := companion(f, nil)
		taken := core.Error{Code: core.RuleViolation, Rule: "member_name_taken"}
		reject(t, f, f.Request(), rename(self(f), variant), taken)
		reject(t, f, f.Request(), rename(self(f), separator+" 小禾 "+separator), taken)
		updated, err := f.Engine.Execute(t.Context(), f.Request(), rename(other, variant))
		if err != nil || core.Object(updated.Body)["name"] != variant {
			t.Fatalf("member should retain their own spelling %q, got %v", variant, err)
		}
		reject(t, f, f.Request(), rename(self(f), "小禾"), taken)
	}
	f := newBook()
	other := companion(f, nil)
	other.Data["name"] = "团团👩‍🚀"
	if _, err := f.Engine.Execute(t.Context(), f.Request(), rename(self(f), "团团👩🚀")); err != nil {
		t.Fatalf("emoji with and without a joiner should remain distinct, got %v", err)
	}
}

func TestPatchRequiresExactlyOneValidName(t *testing.T) {
	f := newBook()
	for _, tc := range []struct {
		label string
		value any
	}{
		{"null", nil}, {"number", 1}, {"object", core.Data{}}, {"empty", ""}, {"blank", " \t\n\u3000"},
		{"invalid UTF-8", "\xff"}, {"nul", "小\x00禾"}, {"too long", strings.Repeat("团", 21)},
		{"too long after trim", " " + strings.Repeat("团", 21) + " "},
		{"leading tab", "\t团团"}, {"trailing tab", "小禾\t"}, {"interior tab", "小\t禾"},
		{"leading newline", "\n小禾"}, {"trailing return", "小禾\r"}, {"line break", "小\r\n禾"},
		{"control", "小\u007f禾"}, {"next line", "\u0085小禾"}, {"line separator", "团团\u2028"},
		{"paragraph separator", "\u2029小禾"}, {"zero width space", "小\u200b禾"},
		{"Arabic letter mark", "\u061c小禾"}, {"left to right mark", "小\u200e禾"}, {"right to left mark", "团团\u200f"},
		{"left to right embedding", "团\u202a团"}, {"right to left embedding", "\u202b小禾"},
		{"pop directional formatting", "团\u202c团"}, {"left to right override", "小\u202d禾"},
		{"right to left override", "小禾\u202e"}, {"left to right isolate", "团\u2066团"},
		{"right to left isolate", "小禾\u2067"}, {"first strong isolate", "\u2068团团"},
		{"pop directional isolate", "团\u2069团"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			reject(t, f, f.Request(), rename(self(f), tc.value), core.Error{Code: core.InvalidRequest, Fields: []string{"name"}})
		})
	}
	cmd := rename(self(f), "团团")
	cmd.Input = core.Data{}
	reject(t, f, f.Request(), cmd, core.Error{Code: core.InvalidRequest, Fields: []string{"name"}})
	for _, key := range []string{"id", "book_id", "version", "updated_by_member_id", "status", "claimed", "pending_removal", "_user_id", "avatar_url", "order", "color", strings.Repeat("团", 129)} {
		cmd = rename(self(f), "团团")
		cmd.Input[key] = nil
		reject(t, f, f.Request(), cmd, core.Error{Code: core.InvalidRequest, Fields: []string{"body"}})
	}
}

func TestPatchChecksVisibilityAndRightsBeforeVersion(t *testing.T) {
	f := newBook()
	other := companion(f, core.NewID())
	cmd := rename(other, "团团")
	req := f.Request()
	req.Actor.MemberID = other.ID
	reject(t, f, req, cmd, core.Error{Code: core.Forbidden})
	cmd.Version = nil
	reject(t, f, req, cmd, core.Error{Code: core.Forbidden})
	for _, status := range []string{"left", "removed"} {
		other.Data["status"] = status
		reject(t, f, req, cmd, core.Error{Code: core.NotFound})
	}
	foreign := testkit.New()
	req.Actor = foreign.Actor
	req.Actor.MemberID = f.Actor.MemberID
	cmd = rename(self(f), "团团")
	reject(t, f, req, cmd, core.Error{Code: core.NotFound})
	req.Actor = core.Actor{}
	reject(t, f, req, cmd, core.Error{Code: core.Unauthenticated})
	cmd.Version = nil
	reject(t, f, f.Request(), cmd, core.Error{Code: core.InvalidRequest, Fields: []string{"If-Match"}})
	cmd.Target = foreign.Actor.MemberID
	reject(t, f, f.Request(), cmd, core.Error{Code: core.NotFound})
}

func TestPatchRespectsConnectionAndArchive(t *testing.T) {
	f := newBook()
	req := f.Request()
	req.Actor.Via, req.Actor.AIConnectionID = core.MCP, core.NewID()
	req.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}}
	cmd := rename(self(f), "小禾")
	reject(t, f, req, cmd, core.Error{Code: core.Forbidden})
	req.Actor.Connection.Write = true
	result, err := f.Engine.Execute(t.Context(), req, cmd)
	if g := f.Image.Groups[result.GroupID]; err != nil || g == nil || g.Via != core.MCP {
		t.Fatalf("write-enabled connection was rejected: %v", err)
	}
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["archived"] = true
	reject(t, f, f.Request(), rename(self(f), "团团"), core.Error{Code: core.BookArchived})
}

func TestActiveNamesReservedExceptTarget(t *testing.T) {
	for _, owner := range []any{nil, core.NewID()} {
		f := newBook()
		other := companion(f, owner)
		reject(t, f, f.Request(), rename(self(f), "\u3000小禾 "), core.Error{Code: core.RuleViolation, Rule: "member_name_taken"})
		if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			if !Available(v, "小禾", other.ID) || Available(v, " 小禾", "") {
				t.Fatal("available name check did not respect the excluded member")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Engine.Execute(t.Context(), f.Request(), rename(self(f), "阿树")); err != nil {
			t.Fatalf("the target's own name was reserved: %v", err)
		}
	}
	for _, status := range []string{"left", "removed"} {
		f := newBook()
		other := companion(f, core.NewID())
		other.Data["status"] = status
		if _, err := f.Engine.Execute(t.Context(), f.Request(), rename(self(f), "小禾")); err != nil {
			t.Fatalf("%s name remained reserved: %v", status, err)
		}
	}
}

func TestBrokenAccountBindingFailsClosedWithSafeDiagnostics(t *testing.T) {
	f := newBook()
	r := companion(f, "小禾")
	_, err := f.Engine.Execute(t.Context(), f.Request(), rename(r, "团团"))
	if !errors.Is(err, fs.ErrInvalid) || f.Delta != nil {
		t.Fatalf("expected invalid stored binding, got %v", err)
	}
	var logs bytes.Buffer
	diagnostic.Failure(diagnostic.New(&logs, slog.LevelInfo, "", ""), "handle request", err)
	var event struct {
		Modules, Steps []string
		Reason         string
	}
	if err = json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	n := len(event.Modules)
	if n == 0 || len(event.Steps) != n || event.Modules[n-1] != "members" ||
		event.Steps[n-1] != "read account binding" || event.Reason != "invalid argument" {
		t.Fatalf("missing failure context: %+v", event)
	}
	for _, private := range []string{"小禾", "团团", f.Actor.UserID, r.ID} {
		if strings.Contains(logs.String(), private) {
			t.Fatal("member details leaked into diagnostics")
		}
	}
	t.Log(logs.String())
}
