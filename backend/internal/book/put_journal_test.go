package book_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func put(body any, version *int64) changes.Command {
	return changes.Command{Name: "putJournal", Target: date, Version: version, Input: core.Data{"body_md": body}}
}

func entries(t *testing.T, body any, day string, count int) []core.Data {
	t.Helper()
	obj := core.Object(body)
	rows, ok := obj["entries"].([]core.Data)
	if len(obj) != 2 || obj["date"] != day || !ok || rows == nil || len(rows) != count {
		t.Fatalf("expected %d entries on %s, got %d on %v", count, day, len(rows), obj["date"])
	}
	return rows
}

func TestDayJournalValidatesDatesForReadsAndWrites(t *testing.T) {
	f, _ := trip()
	bad := []string{"2026-11-30", "2026-12-04", "2026-12-02x", ""}
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		for _, target := range []string{"2026-12-01", date, "2026-12-03"} {
			day, err := book.DayJournal(v, target)
			if err != nil {
				t.Fatal(err)
			}
			entries(t, day, target, 0)
		}
		for _, target := range bad {
			day, err := book.DayJournal(v, target)
			if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.NotFound || day != nil {
				t.Fatalf("unexpected read for %q: %v, %v", target, day, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, target := range bad {
		cmd := put("星原", nil)
		cmd.Target = target
		rejects(t, f, f.Request(), cmd, core.NotFound, "")
	}
	run(t, f, f.Request(), put("星原", nil), 200)
}

func TestJournalDayIncludesOnlyThatDayInMemberOrder(t *testing.T) {
	f, peer := trip()
	other := put("雾川", nil)
	other.Target = "2026-12-01"
	past := run(t, f, f.Request(), other, 200)
	raw := "\n <script>1</script>\n\t**星原**  "
	run(t, f, peer, put("雾川", new(int64(0))), 200)
	out := run(t, f, f.Request(), put(raw, nil), 200)
	rows := entries(t, out.Body, date, 2)
	if rows[0]["body_md"] != raw || rows[0]["member_id"] != f.Actor.MemberID || rows[0]["date"] != date ||
		rows[1]["member_id"] != peer.Actor.MemberID || rows[1]["body_md"] != "雾川" || rows[1]["date"] != date {
		t.Fatal("journals returned in insertion order or with incorrect content", rows)
	}
	if out.GroupID == "" || f.Image.Groups[out.GroupID].Ops[0].After.Data["body_md"] != raw {
		t.Fatal("missing change or transformed Markdown")
	}
	// Leaving the book does not remove the member's earlier writing.
	m := f.Image.Records[core.Key{Kind: "member", ID: peer.Actor.MemberID}]
	m.Data["status"] = "left"
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		read, err := book.DayJournal(v, date)
		if err != nil || !reflect.DeepEqual(read, out.Body) || !reflect.DeepEqual(book.Journals(v, date), rows) {
			t.Fatal("GET, PUT and MCP disagree", read, err)
		}
		earlier, err := book.DayJournal(v, other.Target)
		if err != nil || !reflect.DeepEqual(earlier, past.Body) {
			t.Fatal("another date's entries leaked into the earlier day", earlier, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPutJournalConflictContainsOnlyTheActingMembersEntry(t *testing.T) {
	f, peer := trip()
	run(t, f, f.Request(), put("雾川", nil), 200)
	rejects(t, f, peer, put("星原", new(int64(1))), core.NotFound, "")
	// Even a request bearing a stale member binding resolves to its own account.
	peer.Actor.MemberID = f.Actor.MemberID
	out := run(t, f, peer, put("星原", new(int64(0))), 200)
	rows := entries(t, out.Body, date, 2)
	own := rows[1]
	if rows[0]["body_md"] != "雾川" || own["member_id"] == f.Actor.MemberID || own["updated_by_member_id"] != own["member_id"] {
		t.Fatal("wrong member binding")
	}
	for _, body := range []any{"示例之旅", nil, ""} {
		for _, version := range []*int64{nil, new(int64(0)), new(int64(2))} {
			current := rejects(t, f, peer, put(body, version), core.VersionConflict, "星原")
			if !reflect.DeepEqual(current, own) {
				t.Fatal("wrong current entry", current)
			}
		}
	}
	updated := run(t, f, peer, put("示例之旅", new(int64(1))), 200)
	next := entries(t, updated.Body, date, 2)
	version, _ := core.Int64(next[1]["version"])
	if !reflect.DeepEqual(next[0], rows[0]) || next[1]["id"] != own["id"] || next[1]["body_md"] != "示例之旅" || version != 2 {
		t.Fatal("update crossed members or replaced the entry", next)
	}
}

func TestPutJournalClearNoOpAndRecreate(t *testing.T) {
	for _, value := range []any{nil, ""} {
		f, peer := trip()
		other := run(t, f, peer, put("雾川", nil), 200)
		created := run(t, f, f.Request(), put("星原", nil), 200)
		id := entries(t, created.Body, date, 2)[0].String("id")
		cleared := run(t, f, f.Request(), put(value, new(int64(1))), 200)
		if !reflect.DeepEqual(cleared.Body, other.Body) || len(f.Image.Trash) != 0 {
			t.Fatal("clearing removed another member's entry or created trash")
		}
		group := f.Image.Groups[cleared.GroupID]
		if group == nil || len(group.Ops) != 1 || group.Ops[0].Action != "delete" || group.Ops[0].After.ID != id {
			t.Fatal("missing deletion history")
		}
		count := len(f.Image.Groups)
		for _, version := range []*int64{nil, new(int64(0))} {
			noop := run(t, f, f.Request(), put(value, version), 200)
			if !reflect.DeepEqual(noop.Body, other.Body) || noop.GroupID != "" || len(f.Image.Groups) != count || len(f.Delta.Ops) != 0 {
				t.Fatal("clearing a missing entry wrote changes")
			}
		}
		rejects(t, f, f.Request(), put(value, new(int64(1))), core.NotFound, "")
		renewed := run(t, f, f.Request(), put("示例之旅", new(int64(0))), 200)
		own := entries(t, renewed.Body, date, 2)[0]
		version, _ := core.Int64(own["version"])
		if version != 3 || own["id"] != id || own["body_md"] != "示例之旅" {
			t.Fatal("lost journal version lineage", own)
		}
		rejects(t, f, f.Request(), put("星原", new(int64(1))), core.VersionConflict, "示例之旅")
	}
}

func TestJournalClearUndoOnlyByOriginalAuthor(t *testing.T) {
	f, peer := trip()
	first := run(t, f, f.Request(), put("星原", nil), 200)
	id := entries(t, first.Body, date, 1)[0].String("id")
	cleared := run(t, f, f.Request(), put(nil, new(int64(1))), 200)
	entries(t, cleared.Body, date, 0)
	revert := changes.Command{Name: "revertChangeSet", Target: cleared.GroupID}
	denied := run(t, f, peer, revert, 200)
	if denied.GroupID != "" || len(f.Delta.Ops) != 0 {
		t.Fatal("another member restored the journal")
	}
	own := run(t, f, f.Request(), revert, 200)
	if own.GroupID == "" || len(f.Delta.Ops) != 1 {
		t.Fatal("author could not restore their journal")
	}
	restored := f.Delta.Ops[0].After
	if restored.ID != id || restored.Version != 3 || restored.DeletedAt != nil || restored.Data["body_md"] != "星原" {
		t.Fatal("undo lost journal data", restored)
	}
}

func TestJournalInputAndToolEmptyBodySemantics(t *testing.T) {
	f, peer := trip()
	ai := aiRequest(f)
	for _, name := range []string{"putJournal", "writeJournal"} {
		cmd := put("雾川", nil)
		cmd.Name = name
		for key, val := range (core.Data{"member_id": peer.Actor.MemberID, "date": date, "body_md": 1, "version": 0}) {
			bad := core.Clone(cmd)
			bad.Input[key] = val
			rejects(t, f, ai, bad, core.InvalidRequest, "body_md")
		}
		delete(cmd.Input, "body_md")
		rejects(t, f, ai, cmd, core.InvalidRequest, "body_md")
		cmd.Input["body_md"] = strings.Repeat("雾川", 32768) + "雾"
		rejects(t, f, ai, cmd, core.InvalidRequest, "body_md")
	}
	tool := put(nil, nil)
	tool.Name = "writeJournal"
	rejects(t, f, ai, tool, core.InvalidRequest, "body_md")
	tool.Input["body_md"] = ""
	first := core.Object(run(t, f, ai, tool, 201).Body)
	if first["body_md"] != "" || first["member_id"] != f.Actor.MemberID || !core.ValidID(first.String("id")) {
		t.Fatal("tool did not create empty entry", first)
	}
	rejects(t, f, ai, tool, core.InvalidRequest, "If-Match")
	raw := strings.Repeat("雾川", 32768)
	saved := run(t, f, ai, put(raw, new(int64(1))), 200)
	if entries(t, saved.Body, date, 1)[0]["body_md"] != raw {
		t.Fatal("journal at the character limit was truncated")
	}
	cleared := run(t, f, ai, put("", new(int64(2))), 200)
	entries(t, cleared.Body, date, 0)
}
