package bookexport_test

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookexport"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func personal(t *testing.T, f *trip, r changes.Request, description string) changes.Result {
	t.Helper()
	return f.run(t, r, changes.Command{Name: "createExpense", Input: core.Data{"date": first, "description": description,
		"amount": core.Data{"amount": 1300, "currency": "CNY"}, "split": core.Data{"mode": "personal", "parts": []any{}}}})
}

func TestArchiveJournalsUseDayThenMemberOrderInLiveAndSavedCopies(t *testing.T) {
	f := example()
	var ids []string
	for _, day := range []string{last, first} {
		for _, req := range []changes.Request{f.peer, f.Request()} {
			entry := f.run(t, req, changes.Command{Name: "writeJournal", Target: day, Input: core.Data{"body_md": "雾川"}})
			ids = append(ids, id(entry))
		}
	}
	saved := f.snapshot(t)
	doc := decode(t, f.export(t, f.Request())["book.json"])
	var past core.Data
	for _, snap := range rows(t, doc, "snapshots") {
		if snap["id"] == saved {
			past = core.Object(snap["data"])
		}
	}
	for _, copyOfBook := range []core.Data{doc, past} {
		js := rows(t, copyOfBook, "journals")
		if len(js) != 4 {
			t.Fatal("expected two authors on both days")
		}
		for i, row := range js {
			same(t, row["id"], ids[3-i])
		}
	}
}

func TestArchiveCurrentDataSnapshotAndHistory(t *testing.T) {
	f := example()
	f.itinerary(t)
	f.run(t, f.Request(), changes.Command{Name: "setRate", Target: "JPY", Input: core.Data{"rate": "0.050"}})
	payment := core.Data{"currency": "CNY", "amount": 12345}
	cost := f.create(t, "createExpense", core.Data{"amount": payment})
	receipt := f.upload(t, f.Request(), target("expense", cost), false, "星原")
	f.create(t, "markTransferSent", core.Data{"from_member_id": f.Actor.MemberID, "to_member_id": f.peer.Actor.MemberID, "amount": payment})
	f.create(t, "createBooking", core.Data{"title": "星原"})
	page := f.create(t, "createPage", core.Data{"title": "示例之旅", "body_md": "**雾川**"})
	f.run(t, f.peer, changes.Command{Name: "writeJournal", Target: first, Input: core.Data{"body_md": "星原"}})
	snapshot := f.snapshot(t)
	final := id(f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: snapshot}))
	removed := f.run(t, f.Request(), changes.Command{Name: "deletePage", Target: page, Version: number(1)})
	entries := f.export(t, f.Request())
	doc := decode(t, entries["book.json"])
	same(t, doc["export_version"], 1)
	same(t, doc["exported_at"], f.Now.UTC().Format(time.RFC3339Nano))
	same(t, core.Object(doc["book"])["title"], "示例之旅")
	counts := map[string]int{"members": 2, "days": 2, "items": 2, "legs": 3, "bookings": 1, "expenses": 1, "rates": 1, "transfers": 1, "pages": 0, "journals": 1, "attachments": 1, "snapshots": 3}
	if len(doc) != len(counts)+3 {
		t.Fatalf("unexpected manifest keys: %d", len(doc))
	}
	for key, count := range counts {
		if n := len(rows(t, doc, key)); n != count {
			t.Errorf("%s count = %d, want %d", key, n, count)
		}
	}
	same(t, rows(t, doc, "rates")[0]["rate"], "0.050")
	same(t, rows(t, doc, "transfers")[0]["amount"], payment)
	same(t, find(t, doc, "expenses", cost)["attachment_ids"], []string{receipt})
	same(t, find(t, doc, "attachments", receipt)["target"], target("expense", cost))
	s := find(t, doc, "snapshots", final)
	same(t, s["is_current_final"], true)
	same(t, s["kind"], "final")
	same(t, s["diff_to_now"], 1)
	old := core.Object(s["data"])
	same(t, find(t, old, "pages", page)["body_md"], "**雾川**")
	same(t, find(t, old, "attachments", receipt), core.Data{"id": receipt, "role": "receipt", "target": target("expense", cost)})
	h := decode(t, entries["history.json"])
	same(t, rows(t, h, "trash")[0]["entity_id"], page)
	same(t, rows(t, find(t, h, "changes", removed.GroupID), "ops")[0]["action"], "delete")
}

func TestArchivePrivacyForEachAccountAndAI(t *testing.T) {
	f := example()
	secret := core.NewID()
	for _, kind := range []string{"invite", "share"} {
		f.Seed(kind, f.BookID, core.Data{"enabled": true, "_nonce": secret, "_digest": secret, "token": secret})
	}
	mine := personal(t, f, f.Request(), "阿树")
	theirs := personal(t, f, f.peer, "小禾")
	myInbox := f.upload(t, f.Request(), nil, false, "阿树")
	myReceipt := f.upload(t, f.Request(), target("expense", id(mine)), false, "雾川")
	peerInbox := f.upload(t, f.peer, nil, false, "小禾")
	peerReceipt := f.upload(t, f.peer, target("expense", id(theirs)), false, "星原")
	photo := f.upload(t, f.peer, target("book", f.BookID), true, "示例之旅")
	f.snapshot(t)
	for _, tc := range []struct {
		viewer                                   changes.Request
		cost, hidden                             changes.Result
		inbox, receipt, otherInbox, otherReceipt string
	}{
		{f.Request(), mine, theirs, myInbox, myReceipt, peerInbox, peerReceipt},
		{f.peer, theirs, mine, peerInbox, peerReceipt, myInbox, myReceipt},
	} {
		for _, req := range []changes.Request{tc.viewer, ai(tc.viewer)} {
			files := f.export(t, req)
			checkFiles(t, f, files, tc.inbox, tc.receipt, photo)
			d := decode(t, files["book.json"])
			same(t, rows(t, d, "expenses")[0]["id"], id(tc.cost))
			same(t, core.Object(d["book"])["cover_photo_id"], photo)
			same(t, find(t, d, "attachments", tc.receipt)["visibility"], "private")
			same(t, find(t, d, "attachments", tc.inbox)["role"], "inbox")
			meta := core.Object(rows(t, d, "snapshots")[0]["data"])
			same(t, find(t, meta, "attachments", tc.inbox)["role"], "inbox")
			same(t, find(t, meta, "expenses", id(tc.cost))["attachment_ids"], []string{tc.receipt})
			find(t, decode(t, files["history.json"]), "changes", tc.cost.GroupID)
			absent(t, files, secret, f.Actor.UserID, f.peer.Actor.UserID, "_object", "_digest", "_nonce", "_user_id", "private_to",
				id(tc.hidden), tc.hidden.GroupID, tc.otherInbox, tc.otherReceipt)
		}
	}
}

func checkFiles(t *testing.T, f *trip, files map[string][]byte, ids ...string) {
	t.Helper()
	meta := decode(t, files["book.json"])
	if len(files) != len(ids)+2 || len(rows(t, meta, "attachments")) != len(ids) {
		t.Fatalf("wanted %d attachments, got %d entries", len(ids), len(files))
	}
	for _, key := range ids {
		record := f.Image.Records[core.Key{Kind: "attachment", ID: key}]
		name := "attachments/" + key + "-雾川.jpg"
		if !bytes.Equal(files[name], f.objects[record.Data.String("_object")]) {
			t.Fatalf("missing or wrong bytes for %s", name)
		}
		d := find(t, meta, "attachments", key)
		same(t, d["filename"], "雾川.jpg")
		same(t, d["size"], len(files[name]))
		same(t, core.Object(d["urls"])["content"], "/api/v1/books/"+f.BookID+"/attachments/"+key+"/content")
		absent(t, files, record.Data.String("_object"), record.Data.String("_digest"))
	}
}

func absent(t *testing.T, files map[string][]byte, forbidden ...string) {
	t.Helper()
	for name, data := range files {
		for _, needle := range forbidden {
			if strings.Contains(name, needle) || bytes.Contains(data, []byte(needle)) {
				t.Fatalf("forbidden record or field in %s", name)
			}
		}
	}
}

func TestArchiveDoesNotRepublishRevertedFiling(t *testing.T) {
	f := example()
	item := f.create(t, "createItem", core.Data{"date": first, "title": "雾川"})
	file := f.upload(t, f.peer, nil, false, "星原")
	private := f.snapshot(t)
	filed := f.run(t, f.peer, changes.Command{Name: "fileAttachment", Target: file, Version: number(1), Input: core.Data{"target": target("item", item)}})
	shared := f.snapshot(t)
	now := f.export(t, f.Request())
	checkFiles(t, f, now, file)
	doc := decode(t, now["book.json"])
	before := core.Object(find(t, doc, "snapshots", private)["data"])
	same(t, rows(t, before, "attachments"), []any{})
	same(t, find(t, before, "items", item)["attachment_ids"], []any{})
	public := core.Object(find(t, doc, "snapshots", shared)["data"])
	same(t, find(t, public, "items", item)["attachment_ids"], []string{file})
	f.run(t, f.peer, changes.Command{Name: "revertChangeSet", Target: filed.GroupID})
	now = f.export(t, f.Request())
	checkFiles(t, f, now)
	absent(t, now, file, filed.GroupID)
	own := f.export(t, f.peer)
	checkFiles(t, f, own, file)
	after := decode(t, own["book.json"])
	same(t, find(t, after, "attachments", file)["role"], "inbox")
	prior := core.Object(find(t, after, "snapshots", shared)["data"])
	same(t, find(t, prior, "attachments", file)["role"], "voucher")
}

func TestArchiveOmitsDeletedPhotoFromSnapshotLinksAndContent(t *testing.T) {
	f := example()
	photo := f.upload(t, f.Request(), target("book", f.BookID), true, "星原")
	f.run(t, f.Request(), changes.Command{Name: "patchBook", Target: f.BookID, Version: number(1), Input: core.Data{"cover_photo_id": photo}})
	key := f.snapshot(t)
	f.run(t, f.Request(), changes.Command{Name: "deleteAttachment", Target: photo, Version: number(1)})
	entries := f.export(t, f.Request())
	checkFiles(t, f, entries)
	absent(t, map[string][]byte{"book.json": entries["book.json"]}, photo)
	doc := decode(t, entries["book.json"])
	old := core.Object(find(t, doc, "snapshots", key)["data"])
	same(t, core.Object(old["book"])["cover_photo_id"], nil)
	// The trash view retains the deleted entry's metadata, never its bytes.
	h := decode(t, entries["history.json"])
	same(t, rows(t, h, "trash")[0]["entity_id"], photo)
}

func TestArchiveRejectsHistoricalExpenseWithNewOwner(t *testing.T) {
	f := example()
	shared := f.create(t, "createExpense", core.Data{"amount": core.Data{"amount": 250, "currency": "CNY"}})
	f.snapshot(t)
	find(t, decode(t, f.export(t, f.Request())["book.json"]), "expenses", shared)
	// Simulate a changed owner in an older database. Even a still-public
	// historical image must obey the current account boundary.
	key := core.Key{Kind: "expense", ID: shared}
	row := f.Image.Records[key]
	row.PrivateTo = f.peer.Actor.UserID
	f.Image.Records[key] = row
	absent(t, f.export(t, f.Request()), shared)
}

func TestArchiveRejectsFileWithPrivateDestination(t *testing.T) {
	f := example()
	own := personal(t, f, f.peer, "小禾")
	cost := f.create(t, "createExpense", core.Data{"amount": core.Data{"amount": 250, "currency": "CNY"}})
	file := f.upload(t, f.peer, target("expense", cost), false, "示例之旅")
	checkFiles(t, f, f.export(t, f.Request()), file)
	r := f.Image.Records[core.Key{Kind: "attachment", ID: file}]
	r.Data["target"] = target("expense", id(own))
	entries := f.export(t, f.Request())
	checkFiles(t, f, entries)
	absent(t, map[string][]byte{"book.json": entries["book.json"]}, id(own), file)
	// The owner can see the expense. The file still has a mismatched
	// visibility and must fail the attachment-specific permission check.
	owner := f.export(t, f.peer)
	checkFiles(t, f, owner)
	doc := decode(t, owner["book.json"])
	same(t, find(t, doc, "expenses", id(own))["attachment_ids"], []any{})
}

func TestOnlyAuthorizedMembersCanExport(t *testing.T) {
	f := example()
	outside := testkit.New().Actor
	wrongScope := ai(f.Request()).Actor
	wrongScope.Connection.BookIDs[0] = core.NewID()
	for _, actor := range []core.Actor{outside, wrongScope} {
		err := f.Engine.ReadSnapshots(t.Context(), actor, f.BookID, func(*changes.View) error {
			t.Fatal("unauthorized actor reached export")
			return nil
		})
		if problem, ok := errors.AsType[*core.Error](err); !ok || problem.Code != core.NotFound {
			t.Fatalf("expected hidden book, got %v", err)
		}
	}
	digest := core.NewID()
	f.Seed("share", f.BookID, core.Data{"enabled": true, "_digest": digest})
	if err := f.Engine.ReadShared(t.Context(), digest, nil, func(v *changes.View, _ core.Data) error {
		md, mdErr := bookexport.Markdown(v)
		a, aErr := bookexport.Prepare(v)
		for _, err := range []error{mdErr, aErr} {
			if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.Unauthenticated {
				t.Errorf("expected unauthenticated, got %v", err)
			}
		}
		if md != nil || a != nil {
			t.Fatal("shared reader obtained member data")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestArchiveAbortsOnInvalidStoredRecord(t *testing.T) {
	f := example()
	key := f.create(t, "createBooking", core.Data{"title": "雾川"})
	f.Image.Records[core.Key{Kind: "booking", ID: key}].Data["status"] = nil
	err := f.Engine.ReadSnapshots(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		a, err := bookexport.Prepare(v)
		if a != nil {
			t.Fatal("partial archive returned")
		}
		return err
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("expected invalid booking, got %v", err)
	}
}
