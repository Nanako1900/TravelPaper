package attachments

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestInboxFilingFollowsEachTargetAndUndoRestoresPrivacy(t *testing.T) {
	for _, kind := range []string{"item", "booking", "expense", "personal"} {
		t.Run(kind, func(t *testing.T) {
			f := fixture()
			other := peer(f)
			rowType := kind
			if kind == "personal" {
				rowType = "expense"
			}
			dst := f.Seed(rowType, "", core.Data{})
			if kind == "personal" {
				dst.PrivateTo = f.Actor.UserID
				f.Image.Records[dst.Key] = dst
			}
			id := add(t, f, upload(nil, false))
			in := core.Data{"target": target(rowType, dst.ID)}
			c := change("fileAttachment", id, 1, in)
			reject(t, f, other, c, missing())
			reject(t, f, f.Request(), change(c.Name, id, 1, core.Data{"target": nil}), core.Invalid("target"))
			reject(t, f, f.Request(), change(c.Name, id, 1, core.Data{"target": in["target"], "extra": true}), core.Invalid("target"))
			r := apply(t, f, f.Request(), c)
			d := core.Object(r.Body)
			role := "voucher"
			if rowType == "expense" {
				role = "receipt"
			}
			visibility := "book"
			if kind == "personal" {
				visibility = "private"
			}
			if r.Status != 200 || d["role"] != role || d["visibility"] != visibility || core.Object(d["target"])["id"] != dst.ID {
				t.Fatalf("bad filing: %+v", d)
			}
			_, err := f.Engine.Execute(t.Context(), f.Request(), c)
			problem, ok := errors.AsType[*core.Error](err)
			if !ok || problem.Code != core.VersionConflict || !reflect.DeepEqual(core.Object(problem.Current), d) {
				t.Fatal("wrong stale filing response")
			}
			reject(t, f, f.Request(), change(c.Name, id, 2, in), core.Rule("attachment_already_filed"))
			for _, req := range []changes.Request{f.Request(), other} {
				view(t, f, req, func(v *changes.View) {
					if len(Inbox(v)) != 0 {
						t.Fatal("file still in inbox")
					}
					item, err := Read(v, id)
					if req.Actor == other.Actor && kind == "personal" {
						fail(t, err, missing())
						return
					}
					if err != nil || item.Version != 2 || item.PrivateTo != dst.PrivateTo {
						t.Fatalf("bad permissions: %+v %v", item, err)
					}
					out := core.Data{}
					Include(v, rowType, dst.ID, out)
					if !reflect.DeepEqual(out["attachment_ids"], []any{id}) || out["photo_ids"] != nil {
						t.Fatal(out)
					}
				})
			}
			undone := apply(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: r.GroupID})
			if undone.GroupID == "" {
				t.Fatal("did not undo filing")
			}
			view(t, f, other, func(v *changes.View) {
				_, err := Read(v, id)
				fail(t, err, missing())
				if len(Inbox(v)) != 0 || len(v.Attached(dst.Key)) != 0 {
					t.Fatal("hidden file disclosed")
				}
				_, err = v.Change(r.GroupID)
				fail(t, err, missing())
			})
			view(t, f, f.Request(), func(v *changes.View) {
				items := Inbox(v)
				if len(items) != 1 || items[0]["id"] != id || items[0]["target"] != nil || items[0]["visibility"] != "private" {
					t.Fatal(items)
				}
			})
		})
	}
}

func TestInboxProjectionAndOrderingExcludeForeignHiddenAndRemovedFiles(t *testing.T) {
	f := fixture()
	other := peer(f)
	a := add(t, f, upload(nil, false))
	b := add(t, f, upload(nil, false))
	if b < a {
		a, b = b, a
	}
	f.Now = f.Now.Add(-time.Hour)
	c := add(t, f, upload(nil, false))
	f.Now = f.Now.Add(2 * time.Hour)
	ignored := add(t, f, upload(nil, false))
	apply(t, f, f.Request(), change("deleteAttachment", ignored, 1, nil))
	apply(t, f, other, upload(nil, false))
	view(t, f, f.Request(), func(v *changes.View) {
		rows := Inbox(v)
		var ids []string
		for _, d := range rows {
			id := d.String("id")
			ids = append(ids, id)
			base := "/api/v1/books/" + f.BookID + "/attachments/" + id
			urls := core.Object(d["urls"])
			if urls["thumb"] != base+"/thumb" || urls["content"] != base+"/content" || d["role"] != "inbox" || d["uploaded_by_member_id"] != f.Actor.MemberID || len(d) != 16 || d["taken_at"] != nil || d["target"] != nil || d["photo"] != nil || d["_object"] != nil || d["_digest"] != nil {
				t.Fatalf("bad projection: %+v", d)
			}
		}
		if !slices.Equal(ids, []string{b, a, c}) {
			t.Fatal("expected newest timestamp then descending id", ids)
		}
		_, err := Read(v, ignored)
		fail(t, err, missing())
		trash, err := v.Trash("", 10)
		list, _ := trash["items"].([]core.Data)
		if err != nil || len(list) != 1 || list[0]["title"] != "雾川.jpg" || list[0]["entity_id"] != ignored {
			t.Fatal(trash, err)
		}
	})
	view(t, f, other, func(v *changes.View) {
		if len(Inbox(v)) != 1 {
			t.Fatal("wrong inbox")
		}
		trash, err := v.Trash("", 10)
		items, ok := trash["items"].([]core.Data)
		if err != nil || !ok || len(items) != 0 {
			t.Fatal("private trash disclosed")
		}
	})
}

func TestLivePhotoAndVoucherLimitsAreIndependentAndRecheckedOnRestore(t *testing.T) {
	f := fixture()
	item := f.Seed("item", "", core.Data{"type": "food"})
	dst := target("item", item.ID)
	c := upload(dst, true)
	id := add(t, f, c)
	for range 5 {
		add(t, f, c)
	}
	reject(t, f, f.Request(), c, core.Rule("photo_limit"))
	apply(t, f, f.Request(), change("removePhoto", id, 1, nil))
	var restore changes.Command
	for key := range f.Image.Trash {
		restore = changes.Command{Name: "restoreTrashEntry", Target: key}
	}
	add(t, f, c)
	reject(t, f, f.Request(), restore, core.Rule("photo_limit"))
	for range 99 {
		f.Seed("attachment", "", core.Data{"role": "voucher", "target": dst})
	}
	voucher := upload(dst, false)
	added := add(t, f, voucher)
	reject(t, f, f.Request(), voucher, core.Rule("attachment_limit"))
	receipt := add(t, f, upload(nil, false))
	filing := change("fileAttachment", receipt, 1, core.Data{"target": dst})
	reject(t, f, f.Request(), filing, core.Rule("attachment_limit"))
	reject(t, f, f.Request(), change("removePhoto", added, 1, nil), missing())
	apply(t, f, f.Request(), change("deleteAttachment", added, 1, nil))
	apply(t, f, f.Request(), filing)
	view(t, f, f.Request(), func(v *changes.View) {
		out := core.Data{}
		Include(v, "item", item.ID, out)
		ids, _ := out["attachment_ids"].([]any)
		photos, _ := out["photo_ids"].([]any)
		if len(ids) != 100 || len(photos) != 6 {
			t.Fatal("wrong reverse link counts")
		}
	})
}

func TestCoverSelectionOrderSecondaryAIAndRemovingAnExplicitCover(t *testing.T) {
	for _, kind := range []string{"book", "item", "day"} {
		f := fixture()
		other := peer(f)
		field := "cover_photo_id"
		var parent core.Record
		switch kind {
		case "book":
			parent = f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
		case "item":
			parent = f.Seed(kind, "", core.Data{"type": "food"})
		case "day":
			parent = f.Seed(kind, firstDay, core.Data{})
			field = "photo_id"
		}
		dst := target(kind, parent.ID)
		c := upload(dst, true)
		a := add(t, f, c)
		f.Now = f.Now.Add(time.Hour)
		core.Object(c.Input["photo"])["origin"] = "ai_generated"
		b := add(t, f, c)
		parent = f.Image.Records[parent.Key]
		parent.Data[field] = b
		view(t, f, other, func(v *changes.View) {
			d := core.Data{}
			Include(v, kind, parent.ID, d)
			if d[field] != a || !reflect.DeepEqual(d["photo_ids"], []any{a, b}) {
				t.Fatal("wrong default cover", d)
			}
			d[field] = b
			Include(v, kind, parent.ID, d)
			if d[field] != b {
				t.Fatal("explicit cover replaced")
			}
			if err := CheckPrimary(v, kind, parent.ID, a, "food"); err != nil {
				t.Fatal(err)
			}
			fail(t, CheckPrimary(v, kind, core.NewID(), a, "food"), missing())
			if kind == "item" {
				for _, newType := range []string{"stay", "sight"} {
					fail(t, CheckPrimary(v, kind, parent.ID, a, newType), core.Rule("photo_origin_restricted"))
				}
			}
		})
		reject(t, f, other, change("removePhoto", b, 1, core.Data{"extra": 1}), core.Invalid("body"))
		reject(t, f, other, change("removePhoto", b, 2, nil), &core.Error{Code: core.VersionConflict})
		r := apply(t, f, other, change("removePhoto", b, 1, nil))
		if r.Status != 204 || r.Body != nil || len(f.Image.Groups[r.GroupID].Ops) != 2 || f.Image.Records[parent.Key].Data[field] != nil {
			t.Fatal("explicit reference survived delete")
		}
		view(t, f, f.Request(), func(v *changes.View) {
			d := core.Data{}
			Include(v, kind, parent.ID, d)
			if d[field] != a || !reflect.DeepEqual(d["photo_ids"], []any{a}) {
				t.Fatal(d)
			}
		})
		if kind != "book" {
			apply(t, f, other, changes.Command{Name: "revertChangeSet", Target: r.GroupID})
			if f.Image.Records[parent.Key].Data[field] != b {
				t.Fatal("cover selection did not revert")
			}
		}
	}
}

func TestReadAndReplayRecheckDestinationAndImmutableFields(t *testing.T) {
	f := fixture()
	item := f.Seed("item", "", core.Data{"type": "food"})
	id := add(t, f, upload(target("item", item.ID), false))
	key := core.Key{Kind: "attachment", ID: id}
	voucher := f.Image.Records[key]
	view(t, f, f.Request(), func(v *changes.View) {
		if err := guard(v, nil, voucher); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"_object", "_digest", "mime", "size", "filename", "taken_at", "uploaded_by_member_id", "photo"} {
			r := core.Clone(voucher)
			r.Data[k] = map[string]any{"_object": core.NewID(), "_digest": strings.Repeat("1", 64), "mime": "image/png", "size": 2, "filename": "星原", "taken_at": "2026-12-01T01:00:00Z", "uploaded_by_member_id": core.NewID(), "photo": credit()}[k]
			fail(t, guard(v, &voucher, r), denied())
		}
		r := core.Clone(voucher)
		r.PrivateTo = v.Actor.UserID
		fail(t, guard(v, &voucher, r), denied())
		r = core.Clone(voucher)
		r.Data["role"] = "receipt"
		fail(t, guard(v, &voucher, r), denied())
		r = core.Clone(voucher)
		r.Data["visibility"] = "private"
		fail(t, guard(v, &voucher, r), denied())
		r = core.Clone(voucher)
		r.Data["uploaded_by_member_id"] = core.NewID()
		fail(t, guard(v, nil, r), denied())
	})
	for _, k := range []string{"wrong role", "unknown", "private", "deleted", "visibility"} {
		dst, r := core.Clone(item), core.Clone(voucher)
		switch k {
		case "wrong role":
			r.Data["role"] = "receipt"
		case "unknown":
			r.Data["role"] = "other"
		case "private":
			dst.PrivateTo = f.Actor.UserID
		case "deleted":
			dst.DeletedAt = &f.Now
		case "visibility":
			r.Data["visibility"] = "private"
		}
		f.Image.Records[key] = r
		f.Image.Records[item.Key] = dst
		view(t, f, f.Request(), func(v *changes.View) { _, err := Read(v, id); fail(t, err, missing()) })
	}
}

func TestReplayProtectsSelectedCoverAndRechecksNewUploads(t *testing.T) {
	f := fixture()
	item := f.Seed("item", "", core.Data{"type": "food"})
	c := upload(target("item", item.ID), true)
	core.Object(c.Input["photo"])["origin"] = "ai_generated"
	created := apply(t, f, f.Request(), c)
	id := core.Object(created.Body).String("id")
	parent := f.Image.Records[item.Key]
	parent.Data["cover_photo_id"] = id
	row := f.Image.Records[core.Key{Kind: "attachment", ID: id}]
	undo := changes.Command{Name: "revertChangeSet", Target: created.GroupID}
	if apply(t, f, f.Request(), undo).GroupID != "" {
		t.Fatal("selected photo was removed")
	}
	view(t, f, f.Request(), func(v *changes.View) {
		if r, err := Read(v, id); err != nil || r.ID != id {
			t.Fatal(err)
		}
		for _, k := range []string{"_object", "uploaded_by_member_id", "filename", "photo"} {
			bad := core.Clone(row)
			bad.Data[k] = core.Data{}
			fail(t, guard(v, nil, bad), denied())
		}
		bad := core.Clone(row)
		bad.Data["mime"] = "application/pdf"
		fail(t, guard(v, nil, bad), denied())
	})
	parent = f.Image.Records[item.Key]
	parent.Data["type"] = "sight"
	view(t, f, f.Request(), func(v *changes.View) {
		_, err := Read(v, id)
		fail(t, err, missing())
		fail(t, guard(v, nil, row), core.Rule("photo_origin_restricted"))
	})
	parent.Data["type"] = "food"
	parent.Data["cover_photo_id"] = nil
	if apply(t, f, f.Request(), undo).GroupID == "" || f.Image.Records[row.Key].DeletedAt == nil {
		t.Fatal("unselected creation did not revert")
	}
}

func TestDirectPersonalUploadInheritsAccountAndCannotFileToHiddenExpense(t *testing.T) {
	f := fixture()
	other := peer(f)
	dst := f.Seed("expense", "", core.Data{})
	dst.PrivateTo = f.Actor.UserID
	f.Image.Records[dst.Key] = dst
	c := upload(target("expense", dst.ID), false)
	reject(t, f, other, c, missing())
	id := add(t, f, c)
	view(t, f, f.Request(), func(v *changes.View) {
		r, err := Read(v, id)
		if err != nil || r.PrivateTo != v.Actor.UserID || r.Data["role"] != "receipt" || r.Data["visibility"] != "private" {
			t.Fatal("wrong personal upload")
		}
	})
	view(t, f, other, func(v *changes.View) {
		_, err := Read(v, id)
		fail(t, err, missing())
		if len(v.Attached(dst.Key)) != 0 {
			t.Fatal("private reverse link leaked")
		}
	})
	c.ObjectKey = ".."
	reject(t, f, f.Request(), c, core.Invalid("file"))
	inbox := core.Object(apply(t, f, other, upload(nil, false)).Body).String("id")
	reject(t, f, other, change("fileAttachment", inbox, 1, core.Data{"target": c.Input["target"]}), missing())
	r := f.Image.Records[core.Key{Kind: "attachment", ID: inbox}]
	r.PrivateTo = ""
	r.Data["visibility"] = "book"
	f.Image.Records[r.Key] = r
	view(t, f, f.Request(), func(v *changes.View) {
		_, err := Read(v, inbox)
		fail(t, err, missing())
		if len(Inbox(v)) != 0 {
			t.Fatal("shared inbox")
		}
	})
}
