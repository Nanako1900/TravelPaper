package history_test

import (
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

func fileTrip() *trip {
	f := setup()
	attachments.Register(f.Engine)
	books.Register(f.Engine)
	b := f.row("book", f.BookID)
	b.Data["archived"], b.Data["cover_photo_id"] = false, nil
	return f
}

func target(kind, key string) core.Data {
	return core.Data{"type": kind, "id": key}
}

func upload(dst core.Data, photo bool) changes.Command {
	const key = "0195f000-0000-7000-8000-000000000502"
	cmd := changes.Command{Name: "uploadAttachment", ObjectKey: key, ObjectChecks: map[string]bool{key: true}, Input: core.Data{
		"filename": "雾川.jpg", "size": 1, "mime": "image/jpeg", "_digest": strings.Repeat("2", 64),
	}}
	if dst != nil {
		cmd.Input["target"] = dst
	}
	if photo {
		cmd.Name = "addPhoto"
		cmd.Input["photo"] = core.Data{"source_name": "星原", "source_url": "https://example.invalid/image", "origin": "own", "license": "CC0", "author": "阿树"}
	}
	return cmd
}

func fileInbox(key string, version int64, dst core.Data) changes.Command {
	return changes.Command{Name: "fileAttachment", Target: key, Version: number(version), Input: core.Data{"target": dst}}
}

func restoreGroup(group string) changes.Command {
	return changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": group}}
}

func restoreVersion(src string, scopes ...string) changes.Command {
	c := changes.Command{Name: "restoreSnapshot", Target: src}
	if len(scopes) != 0 {
		c.Input = core.Data{"scopes": scopes}
	}
	return c
}

func (f *trip) assertInbox(t *testing.T, key string, version int64) {
	t.Helper()
	row := f.row("attachment", key)
	if row.DeletedAt != nil || row.PrivateTo != f.Actor.UserID || row.Version != version || row.Data["role"] != "inbox" ||
		row.Data["visibility"] != "private" || row.Data["target"] != nil || row.Data["uploaded_by_member_id"] != f.Actor.MemberID {
		t.Fatal("restored filing did not return to the uploader")
	}
	f.read(t, f.peer.Actor, func(v *changes.View) {
		_, err := attachments.Read(v, key)
		expectMissing(t, nil, err)
		same(t, attachments.Inbox(v), []core.Data{})
	})
}

func TestCompareFilesUsesOnlyRoleAndTargetInTheirOwnSection(t *testing.T) {
	f := fileTrip()
	item := f.item(t, first, "星原")
	booking := id(f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "星原"}}))
	cost := id(f.run(t, f.Request(), purchase(200, "CNY")))
	mine := id(f.run(t, f.Request(), personal(100)))
	src := id(f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: f.save(t)}))
	type example struct {
		section, role string
		dst           core.Data
		private       bool
	}
	files := []example{
		{first, "voucher", target("item", item), false},
		{first, "photo", target("item", item), false},
		{second, "photo", target("day", second), false},
		{"pages", "photo", target("book", f.BookID), false},
		{"bookings", "voucher", target("booking", booking), false},
		{"ledger", "receipt", target("expense", cost), false},
		{"ledger", "receipt", target("expense", mine), true},
		{"pages", "inbox", nil, true},
	}
	created := make([]changes.Result, len(files))
	for i, tc := range files {
		created[i] = f.run(t, f.ai, upload(tc.dst, tc.role == "photo"))
	}
	for _, actor := range []core.Actor{f.Actor, f.peer.Actor} {
		report := f.diff(t, actor, src, "now", true)
		n := 0
		for i, tc := range files {
			if tc.private && actor.UserID != f.Actor.UserID {
				continue
			}
			n++
			fields := []core.Data{{"name": "role", "before": nil, "after": tc.role}}
			if tc.dst != nil {
				fields = append(fields, core.Data{"name": "target", "before": nil, "after": tc.dst})
			}
			same(t, entry(t, report, tc.section, id(created[i])), core.Data{
				"entity": "attachment", "entity_id": id(created[i]), "version": 1, "kind": "add", "title": nil,
				"fields": fields, "count": 1, "change_set_id": created[i].GroupID,
				"actor": core.Data{"member_id": f.Actor.MemberID, "via": "mcp", "ai_connection_id": f.ai.Actor.AIConnectionID, "client_name": "团团"},
			})
		}
		summary := core.Object(report["summary"])
		same(t, summary["by_category"], core.Data{"items": 0, "legs": 0, "bookings": 0, "ledger": 0, "pages": 0, "attachments": n})
		if summary["total"] != n || summary["via_ai"] != n {
			t.Fatal("incorrect file counts")
		}
		f.read(t, actor, func(v *changes.View) {
			base := history.Baseline(v)
			if base["changes_since"] != n || base["ai_changes_since"] != n {
				t.Fatalf("wrong baseline %v", base)
			}
			page, err := history.List(v, "", 10)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, snapshot := range array(t, page, "items") {
				if snapshot["id"] == src {
					found = snapshot["diff_to_now"] == n
				}
			}
			if !found {
				t.Fatal("missing final or incorrect visible file count")
			}
			same(t, history.Drifts(v), map[string]int{first: 2, second: 1})
		})
	}
}

func TestMalformedTargetsNeverExposeNestedFieldsOrPrivateDestinations(t *testing.T) {
	f := fileTrip()
	item := f.item(t, first, "星原")
	expense := id(f.run(t, f.Request(), personal(100)))
	f.Seed("booking", "..", core.Data{"title": "星原"})
	src := f.save(t)
	bad := target("item", item)
	bad["url"] = "https://example.invalid/image"
	file := f.Seed("attachment", "", core.Data{"role": "voucher", "visibility": "book", "target": bad})
	invalidID := f.Seed("attachment", "", core.Data{"role": "voucher", "visibility": "book", "target": target("booking", "..")})
	hidden := f.Seed("attachment", "", core.Data{"role": "receipt", "visibility": "book", "target": target("expense", expense)})
	for _, req := range []changes.Request{f.Request(), f.peer} {
		report := f.diff(t, req.Actor, src, "now", false)
		if core.Object(report["summary"])["total"] != 2 {
			t.Fatalf("invalid destination exposed %v", report)
		}
		fields := []core.Data{{"name": "role", "before": nil, "after": "voucher"}}
		same(t, entry(t, report, "pages", file.ID)["fields"], fields)
		same(t, entry(t, report, "pages", invalidID.ID)["fields"], fields)
		stale := f.reject(t, req, single(src, "attachment", file.ID, 0), core.VersionConflict, "")
		same(t, stale["fields"], fields)
		if f.reject(t, req, single(src, "attachment", hidden.ID, 0), core.NotFound, "") != nil {
			t.Fatal("private target leaked in conflict")
		}
	}
}

func TestSingleFilingRestoresOwnershipAndAllowsSameRoleRetarget(t *testing.T) {
	f := fileTrip()
	firstItem := target("item", f.item(t, first, "雾川"))
	secondItem := target("item", f.item(t, second, "星原"))
	key := id(f.run(t, f.Request(), upload(nil, false)))
	src := f.save(t)
	filed := f.run(t, f.Request(), fileInbox(key, 1, firstItem))
	shared := id(f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: f.save(t)}))
	stale := f.reject(t, f.Request(), single(src, "attachment", key, 1), core.VersionConflict, "")
	same(t, stale, core.Data{"entity": "attachment", "entity_id": key, "date": nil, "version": 2, "updated_by_member_id": f.Actor.MemberID,
		"fields": []core.Data{{"name": "role", "before": nil, "after": "voucher"}, {"name": "target", "before": nil, "after": firstItem}}})
	cmd := single(src, "attachment", key, 2)
	for _, field := range []any{"target", "visibility", "filename", "_object", "photo", nil} {
		cmd.Input["field"] = field
		f.reject(t, f.Request(), cmd, core.InvalidRequest, "field")
	}
	cmd.Input["field"] = "role"
	f.reject(t, f.peer, cmd, core.NotFound, "")
	f.reject(t, f.peer, restoreGroup(filed.GroupID), core.NotFound, "")
	checkRestore(t, f.run(t, f.peer, restoreVersion(src)), 0)
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	f.assertInbox(t, key, 3)
	unfiled := entry(t, f.diff(t, f.Actor, shared, "", false), first, key)
	same(t, unfiled["fields"], []core.Data{{"name": "role", "before": "voucher", "after": "inbox"}, {"name": "target", "before": firstItem, "after": nil}})
	same(t, f.diff(t, f.peer.Actor, src, shared, false)["sections"], []core.Data{})
	if f.reject(t, f.peer, single(shared, "attachment", key, 2), core.NotFound, "") != nil {
		t.Fatal("stale private data leaked")
	}
	f.run(t, f.Request(), fileInbox(key, 3, secondItem))
	change := entry(t, f.diff(t, f.Actor, shared, "", false), second, key)
	same(t, change["fields"], []core.Data{{"name": "target", "before": firstItem, "after": secondItem}})
	f.read(t, f.Actor, func(v *changes.View) {
		same(t, history.Drifts(v), map[string]int{first: 1, second: 1})
	})
	cmd = single(shared, "attachment", key, 4)
	cmd.Input["field"] = "role"
	checkRestore(t, f.run(t, f.ai, cmd), 1)
	same(t, f.row("attachment", key).Data["target"], firstItem)
	cmd.Version = number(5)
	checkRestore(t, f.run(t, f.Request(), cmd), 0)
}

func TestCrossBookFileHistoryNeverReachesViewOrRestore(t *testing.T) {
	f := fileTrip()
	src := f.save(t)
	report := f.run(t, f.Request(), upload(target("day", first), true))
	other := fileTrip()
	outsider := other.Request()
	outsider.BookID = f.BookID
	for _, cmd := range []changes.Command{single(src, "attachment", id(report), 0), restoreGroup(report.GroupID), restoreVersion(src)} {
		if f.reject(t, outsider, cmd, core.NotFound, "") != nil {
			t.Fatal("outsider saw current file")
		}
	}
	err := f.Engine.ReadSnapshots(t.Context(), outsider.Actor, f.BookID, func(*changes.View) error {
		t.Fatal("outsider reached file history")
		return nil
	})
	expectMissing(t, nil, err)
	for _, cmd := range []changes.Command{single(src, "attachment", id(report), 1), restoreGroup(report.GroupID), restoreVersion(src)} {
		other.reject(t, other.Request(), cmd, core.NotFound, "")
	}
}

func TestAllFileRestoreModesRequireRegisteredGuard(t *testing.T) {
	f := fileTrip()
	src := f.save(t)
	added := f.run(t, f.Request(), upload(target("day", first), true))
	f.Engine = changes.NewWithRepository(f.Fixture)
	history.Register(f.Engine)
	for _, cmd := range []changes.Command{single(src, "attachment", id(added), 1), restoreGroup(added.GroupID), restoreVersion(src)} {
		checkRestore(t, f.run(t, f.Request(), cmd), 0, skipped("attachment", id(added), "forbidden"))
	}
	if f.row("attachment", id(added)).DeletedAt != nil || f.Image.Groups[added.GroupID].Status != "applied" {
		t.Fatal("unguarded file operation")
	}
}

func TestGroupRestoreChecksLiveDestinationBeforeSelectingAnAttachment(t *testing.T) {
	f := fileTrip()
	cost := id(f.run(t, f.Request(), purchase(200, "CNY")))
	receipt := f.run(t, f.Request(), upload(target("expense", cost), false))
	// A stale public file must not grant access to a private destination.
	row := f.row("expense", cost)
	row.PrivateTo = f.Actor.UserID
	f.Image.Records[row.Key] = row
	f.reject(t, f.peer, restoreGroup(receipt.GroupID), core.RuleViolation, "not_applied")
	if f.row("attachment", id(receipt)).DeletedAt != nil || f.Image.Groups[receipt.GroupID].Status != "applied" {
		t.Fatal("group reversal bypassed the live destination check")
	}
}
