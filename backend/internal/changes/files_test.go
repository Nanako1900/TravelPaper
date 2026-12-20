package changes_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestFileRestorationRequiresItsOwnReplayGuard(t *testing.T) {
	f := testkit.New()
	verify := func(want bool) {
		t.Helper()
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			if v.CanRestoreFiles() != want {
				t.Fatalf("file restore availability, want %v", want)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(*changes.View, *core.Record, core.Record) error { return &core.Error{Code: core.Forbidden} }
	f.Engine.Guard("item", check)
	verify(false)
	f.Engine.Guard("attachment", check)
	verify(true)
}

func fileFixture() (*testkit.Fixture, changes.Request) {
	f, ai := aiFixture()
	fixtureVersions(f)
	f.Engine.Register("newFile", changes.Policy{History: true}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.CreateAttachment(c.Input, c, ed.Actor.UserID)
		return changes.Result{Body: ed.Render(r), Status: 201}, err
	})
	f.Engine.Register("fileInbox", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.FileInbox(c.Target, c.Version, c.Input)
		return changes.Result{Body: ed.Render(r)}, err
	})
	f.Engine.Register("removeFile", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.Check("attachment", c.Target, c.Version)
		if err != nil {
			return changes.Result{}, err
		}
		return changes.Result{Status: 204}, ed.Delete(r, c.Version)
	})
	f.Engine.Register("restoreFile", changes.Policy{Snapshots: true}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		ok, err := ed.RestoreRecord(c.Target, core.Key{Kind: "attachment", ID: c.Input.String("id")}, c.Input.String("field"))
		return changes.Result{Body: core.Data{"ok": ok}}, err
	})
	return f, ai
}

func newFile() changes.Command {
	key := core.NewID()
	return changes.Command{Name: "newFile", ObjectKey: key, ObjectChecks: map[string]bool{key: true}, Input: core.Data{"role": "inbox", "visibility": "private", "target": nil, "filename": "雾川.png", "_digest": strings.Repeat("3", 64)}}
}

func TestOnlyVerifiedObjectsAreAdoptedAndRetriesBoundDuplicateReads(t *testing.T) {
	f, _ := fileFixture()
	cmd := newFile()
	cmd.ObjectChecks = nil
	need := func(want string) {
		t.Helper()
		_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
		n, ok := errors.AsType[*changes.NeedObject](err)
		if !ok || n.Key != want || n.Error() != "file object needs verification" || len(f.Image.Groups) != 0 {
			t.Fatalf("expected verification before committing, got %v", err)
		}
	}
	need(cmd.ObjectKey)
	keys := []string{}
	for range 6 {
		key := core.NewID()
		keys = append(keys, key)
		f.Seed("attachment", "", core.Data{"_object": key, "_digest": cmd.Input["_digest"]})
	}
	slices.Sort(keys)
	cmd.ObjectChecks = map[string]bool{}
	for i := 5; i >= 2; i-- {
		need(keys[i])
		cmd.ObjectChecks[keys[i]] = false
	}
	need(cmd.ObjectKey)
	cmd.ObjectChecks[cmd.ObjectKey] = true
	if r := addFile(t, f, cmd); r.Data.String("_object") != cmd.ObjectKey {
		t.Fatal("adopted damaged duplicate")
	}
}

func addFile(t *testing.T, f *testkit.Fixture, c changes.Command) core.Record {
	t.Helper()
	body := core.Object(success(t, f, f.Request(), c).Body)
	if body["_object"] != nil || body["_digest"] != nil || !core.ValidID(body.String("id")) {
		t.Fatalf("unexpected projection %v", body)
	}
	return f.Image.Records[core.Key{Kind: "attachment", ID: body.String("id")}]
}

func TestUploadRetryUsesDigestAndDedupSurvivesTrash(t *testing.T) {
	f, _ := fileFixture()
	c := newFile()
	req := f.Request()
	req.IdempotencyKey = core.NewID()
	first := success(t, f, req, c)
	id := core.Object(first.Body).String("id")
	c2 := newFile()
	second := success(t, f, req, c2)
	if first.GroupID != second.GroupID || core.Object(second.Body).String("id") != id {
		t.Fatal("retry created another attachment")
	}
	c2.Input["_digest"] = strings.Repeat("1", 64)
	_, err := f.Engine.Execute(t.Context(), req, c2)
	_ = expect(t, err, core.RuleViolation, "idempotency_key_reused")
	v := int64(1)
	success(t, f, f.Request(), changes.Command{Name: "removeFile", Target: id, Version: &v})
	verified := newFile()
	verified.ObjectChecks[c.ObjectKey] = true
	next := addFile(t, f, verified)
	if next.ID == id || next.Data.String("_object") != c.ObjectKey {
		t.Fatal("tombstone no longer holds shared content")
	}
	if addFile(t, f, c2).Data.String("_object") != c2.ObjectKey {
		t.Fatal("distinct file aliased")
	}
	path, digest := newFile(), newFile()
	path.ObjectKey = "../" + path.ObjectKey
	digest.Input["_digest"] = strings.Repeat("3", 63)
	for _, bad := range []changes.Command{path, digest} {
		_, err = f.Engine.Execute(t.Context(), f.Request(), bad)
		if fields := expect(t, err, core.InvalidRequest, "").Fields; len(fields) != 1 || fields[0] != "file" {
			t.Fatal(fields)
		}
	}
}

func TestOnlyPendingNewUploadsOwnObjects(t *testing.T) {
	for _, discard := range []bool{false, true} {
		f, ai := fileFixture()
		ai.Actor.Connection.HoldChanges = true
		first := newFile()
		group := heldResult(t, success(t, f, ai, first))
		if discard {
			success(t, f, f.Request(), changes.Command{Name: "discardChangeSet", Target: group})
		}
		next := newFile()
		next.ObjectChecks[first.ObjectKey] = true
		want := first.ObjectKey
		if discard {
			want = next.ObjectKey
		}
		r := addFile(t, f, next)
		if r.Data.String("_object") != want {
			t.Fatalf("incorrect dedup of held upload, discarded=%t", discard)
		}
	}
}

func TestFileInboxMovesVisibilityAndSnapshotRestoresOwnership(t *testing.T) {
	for _, kind := range []string{"item", "expense", "booking", "personal"} {
		t.Run(kind, func(t *testing.T) {
			f, _ := fileFixture()
			target := kind
			if kind == "personal" {
				target = "expense"
			}
			dst := f.Seed(target, "", core.Data{})
			if kind == "personal" {
				dst.PrivateTo = f.Actor.UserID
				f.Image.Records[dst.Key] = dst
			}
			r := addFile(t, f, newFile())
			save := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
			cmd := changes.Command{Name: "fileInbox", Target: r.ID, Version: &r.Version, Input: core.Data{"type": target, "id": dst.ID}}
			filed := success(t, f, f.Request(), cmd)
			live := f.Image.Records[r.Key]
			role, visibility := "voucher", "book"
			if target == "expense" {
				role = "receipt"
			}
			if kind == "personal" {
				visibility = "private"
			}
			if live.Version != 2 || live.PrivateTo != dst.PrivateTo || live.Data.String("role") != role || live.Data.String("visibility") != visibility || core.Object(live.Data["target"]).String("id") != dst.ID || live.Data["_object"] != r.Data["_object"] || f.Image.Groups[filed.GroupID].Ops[0].Before.PrivateTo != f.Actor.UserID {
				t.Fatal("wrong owner, role or before image")
			}
			cmd.Version = &live.Version
			_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
			_ = expect(t, err, core.RuleViolation, "attachment_already_filed")
			restore := changes.Command{Name: "restoreFile", Target: core.Object(save.Body).String("id"), Input: core.Data{"id": r.ID, "field": "target"}}
			_, err = f.Engine.Execute(t.Context(), f.Request(), restore)
			_ = expect(t, err, core.InvalidRequest, "")
			restore.Input["field"] = "role"
			res := success(t, f, f.Request(), restore)
			private := f.Image.Records[r.Key]
			if !core.Object(res.Body).Bool("ok") || private.PrivateTo != f.Actor.UserID || private.Data["target"] != nil || private.Version != 3 || private.Data.String("visibility") != "private" || private.Data.String("role") != "inbox" {
				t.Fatal("restored shared inbox")
			}
			undo(t, f, res.GroupID)
			if back := f.Image.Records[r.Key]; back.PrivateTo != dst.PrivateTo || back.Data.String("role") != role || back.Version != 4 {
				t.Fatal("undo of restore lost owner")
			}
		})
	}
}

func TestSnapshotNeverResurrectsExpiredFileEvenWhenHeld(t *testing.T) {
	for _, mode := range []string{"purged", "expired", "held", "missing"} {
		t.Run(mode, func(t *testing.T) {
			f, ai := fileFixture()
			r := addFile(t, f, newFile())
			saved := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
			success(t, f, f.Request(), changes.Command{Name: "removeFile", Target: r.ID, Version: &r.Version})
			restore := changes.Command{Name: "restoreFile", Target: core.Object(saved.Body).String("id"), Input: core.Data{"id": r.ID}}
			if mode == "held" {
				ai.Actor.Connection.HoldChanges = true
				group := heldResult(t, success(t, f, ai, restore))
				delete(f.Image.Records, r.Key)
				f.Now = f.Now.Add(30 * 24 * time.Hour)
				res := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: group})
				if core.Object(res.Body).String("status") != "discarded" {
					t.Fatal("pending reference reactivated purged file")
				}
			} else {
				if mode != "missing" {
					f.Now = f.Now.Add(30 * 24 * time.Hour)
				}
				if mode == "purged" || mode == "missing" {
					delete(f.Image.Records, r.Key)
				}
				_, err := f.Engine.Execute(t.Context(), f.Request(), restore)
				_ = expect(t, err, core.NotFound, "")
			}
			if row, ok := f.Image.Records[r.Key]; ok && row.DeletedAt == nil {
				t.Fatal("resurrected expired file")
			}
		})
	}
}

func TestTargetRemovalCascadesAndUndoLeavesLaterFilesAlone(t *testing.T) {
	f, _ := fileFixture()
	cmd := addItems(1)[0]
	added := success(t, f, f.Request(), cmd)
	r := addFile(t, f, newFile())
	success(t, f, f.Request(), changes.Command{Name: "fileInbox", Target: r.ID, Version: &r.Version, Input: core.Data{"type": "item", "id": cmd.Target}})
	key := core.Key{Kind: "item", ID: cmd.Target}
	if undo(t, f, added.GroupID).GroupID != "" || f.Image.Records[key].DeletedAt != nil {
		t.Fatal("undo orphaned a new voucher")
	}
	photo := f.Seed("attachment", "", core.Data{"role": "photo", "target": core.Data{"type": "item", "id": cmd.Target}})
	unrelated := f.Seed("attachment", "", core.Data{"role": "photo", "target": core.Data{"type": "day", "id": "2026-12-01"}})
	item := f.Image.Records[key]
	item.Data["cover_photo_id"] = photo.ID
	removed := success(t, f, f.Request(), changes.Command{Name: "erase", Target: cmd.Target, Version: &item.Version})
	ops := f.Image.Groups[removed.GroupID].Ops
	if len(ops) != 4 || ops[0].After.Data["cover_photo_id"] != nil || ops[3].After.Key != key || len(f.Image.Trash) != 3 || f.Image.Records[r.Key].DeletedAt == nil || f.Image.Records[photo.Key].DeletedAt == nil || f.Image.Records[unrelated.Key].DeletedAt != nil {
		t.Fatal("wrong cascade order or scope")
	}
	undo(t, f, removed.GroupID)
	if len(f.Image.Trash) != 0 || f.Image.Records[key].Data.String("cover_photo_id") != photo.ID || f.Image.Records[r.Key].DeletedAt != nil || f.Image.Records[photo.Key].DeletedAt != nil {
		t.Fatal("restore did not reverse dependency order")
	}
}

func TestFileInboxNeverTargetsHiddenOrUnsupportedRows(t *testing.T) {
	f, _ := fileFixture()
	r := addFile(t, f, newFile())
	dst := f.Seed("expense", "", core.Data{})
	dst.PrivateTo = core.NewID()
	f.Image.Records[dst.Key] = dst
	cmd := changes.Command{Name: "fileInbox", Target: r.ID, Version: &r.Version, Input: core.Data{"type": "expense", "id": dst.ID}}
	for _, target := range []core.Data{cmd.Input, {"type": "day", "id": "2026-12-01"}, {"type": "book", "id": f.BookID}} {
		cmd.Input = target
		_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
		_ = expect(t, err, core.NotFound, "")
	}
	dst.PrivateTo = ""
	f.Image.Records[dst.Key] = dst
	cmd.Input = core.Data{"type": "expense", "id": dst.ID}
	cmd.Version = nil
	_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	if fields := expect(t, err, core.InvalidRequest, "").Fields; len(fields) != 1 || fields[0] != "If-Match" {
		t.Fatal(fields)
	}
	cmd.Version = &r.Version
	r.PrivateTo = ""
	f.Image.Records[r.Key] = r
	_, err = f.Engine.Execute(t.Context(), f.Request(), cmd)
	_ = expect(t, err, core.NotFound, "")
	if len(f.Image.Groups) != 1 || f.Image.Records[r.Key].Version != 1 {
		t.Fatal("invalid filing committed")
	}
}
