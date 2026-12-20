package attachments

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const firstDay = "2026-12-01"

func fixture() *testkit.Fixture {
	f := testkit.New()
	f.Now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "start_date": firstDay, "end_date": "2026-12-03"})
	Register(f.Engine)
	return f
}

func peer(f *testkit.Fixture) changes.Request {
	user := core.NewID()
	m := f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "_user_id": user})
	return changes.Request{Actor: core.Actor{UserID: user, MemberID: m.ID, Via: core.Web}, BookID: f.BookID}
}

func fail(t *testing.T, err error, expected error) {
	t.Helper()
	want, valid := errors.AsType[*core.Error](expected)
	p, ok := errors.AsType[*core.Error](err)
	if !valid || !ok || p.Code != want.Code || p.Rule != want.Rule || !slices.Equal(p.Fields, want.Fields) {
		t.Fatalf("got %+v, want %+v", p, want)
	}
}

func apply(t *testing.T, f *testkit.Fixture, req changes.Request, c changes.Command) changes.Result {
	t.Helper()
	r, err := f.Engine.Execute(t.Context(), req, c)
	if err != nil {
		t.Fatalf("%s: %+v", c.Name, err)
	}
	return r
}

func reject(t *testing.T, f *testkit.Fixture, req changes.Request, c changes.Command, want error) {
	t.Helper()
	before := f.Image
	_, err := f.Engine.Execute(t.Context(), req, c)
	fail(t, err, want)
	if f.Image != before {
		t.Fatal("rejected change committed")
	}
}

func view(t *testing.T, f *testkit.Fixture, req changes.Request, fn func(*changes.View)) {
	t.Helper()
	if err := f.Engine.Read(t.Context(), req.Actor, req.BookID, func(v *changes.View) error { fn(v); return nil }); err != nil {
		t.Fatal(err)
	}
}

func target(kind, id string) core.Data { return core.Data{"type": kind, "id": id} }

func credit() core.Data {
	return core.Data{"source_name": "星原", "source_url": "https://example.invalid/image", "origin": "external", "license": "CC0", "author": "阿树"}
}

func upload(dst core.Data, photo bool) changes.Command {
	const key = "0195f000-0000-7000-8000-000000000502"
	c := changes.Command{Name: "uploadAttachment", ObjectKey: key, ObjectChecks: map[string]bool{key: true}, Input: core.Data{"filename": "雾川.jpg", "size": 1, "mime": "image/jpeg", "_digest": strings.Repeat("2", 64)}}
	if dst != nil {
		c.Input["target"] = dst
	}
	if photo {
		c.Name = "addPhoto"
		c.Input["photo"] = credit()
	}
	return c
}

func add(t *testing.T, f *testkit.Fixture, c changes.Command) string {
	t.Helper()
	r := apply(t, f, f.Request(), c)
	d := core.Object(r.Body)
	if r.Status != 201 || !core.ValidID(d.String("id")) || !core.ValidID(r.GroupID) {
		t.Fatalf("bad upload: %+v", r)
	}
	return d.String("id")
}

func change(name, id string, version int64, d core.Data) changes.Command {
	return changes.Command{Name: name, Target: id, Version: &version, Input: d}
}

func TestMetadataRejectsUntrustedNamesDatesSizesAndKeys(t *testing.T) {
	f := fixture()
	c := upload(nil, false)
	c.Input["taken_at"] = "2026-12-01T09:00:00.123456789Z"
	c.Input["size"] = object.MaxFileBytes
	c.Input["filename"] = strings.Repeat("雾", 200)
	add(t, f, c)
	for _, tc := range []struct {
		k     string
		v     any
		field string
	}{
		{"filename", "..", "filename"}, {"filename", ".", "filename"}, {"filename", "/雾川", "filename"}, {"filename", "a\\b", "filename"},
		{"filename", "雾\n川", "filename"}, {"filename", " ", "filename"}, {"filename", strings.Repeat("雾", 201), "filename"},
		{"taken_at", "2026-02-29T09:00:00Z", "taken_at"}, {"taken_at", "2026-12-01T09:00:00+00:00", "taken_at"},
		{"taken_at", "2026-12-01T09:00:00.1234567890Z", "taken_at"}, {"taken_at", "2026-12-01T09:00:00,123Z", "taken_at"},
		{"taken_at", "2026-12-01T9:00:00.1Z", "taken_at"},
		{"size", 0, "file"}, {"size", object.MaxFileBytes + 1, "file"}, {"mime", "text/plain", "file"},
		{"_digest", strings.Repeat("1", 62), "file"}, {"_digest", strings.Repeat("u", 64), "file"}, {"_digest", strings.Repeat("A", 64), "file"},
		{"target", nil, "target"}, {"target", false, "target"}, {"photo", nil, "photo"}, {"photo", credit(), "photo"}, {"_object", core.NewID(), "body"}, {"role", "photo", "body"},
	} {
		c = upload(nil, false)
		c.Input[tc.k] = tc.v
		reject(t, f, f.Request(), c, core.Invalid(tc.field))
	}
	c = upload(nil, false)
	c.Target = core.NewID()
	reject(t, f, f.Request(), c, core.Invalid("body"))
	c = upload(nil, false)
	c.Version = new(int64)
	reject(t, f, f.Request(), c, core.Invalid("body"))
}

func TestPhotoRequiresCreditForEachOriginAndAnImage(t *testing.T) {
	f := fixture()
	dst := target("book", f.BookID)
	for _, origin := range []string{"external", "ai_generated", "own"} {
		c := upload(dst, true)
		p := core.Object(c.Input["photo"])
		p["origin"] = origin
		id := add(t, f, c)
		r := f.Image.Records[core.Key{Kind: "attachment", ID: id}]
		if r.Data.String("role") != "photo" || r.Data.String("visibility") != "book" || r.PrivateTo != "" || !reflect.DeepEqual(core.Object(r.Data["photo"]), p) {
			t.Fatal("lost attribution")
		}
		for k, value := range p {
			// A saved credit is complete even when the upload allowed defaults.
			view(t, f, f.Request(), func(v *changes.View) {
				bad := core.Clone(r)
				delete(core.Object(bad.Data["photo"]), k)
				fail(t, guard(v, nil, bad), denied())
			})
			if origin != "own" || k == "origin" {
				delete(p, k)
				reject(t, f, f.Request(), c, core.Invalid("photo"))
			}
			if origin != "own" || k != "license" && k != "source_url" {
				p[k] = nil
				reject(t, f, f.Request(), c, core.Invalid("photo"))
			}
			p[k] = value
		}
	}
	for key, bad := range map[string][]any{"origin": {"other"}, "author": {" ", "阿\n树"}, "source_name": {strings.Repeat("雾", 201)}, "license": {nil}, "source_url": {"http://example.invalid", "https://", "https://x@example.invalid/"}, "extra": {false}} {
		for _, val := range bad {
			c := upload(dst, true)
			core.Object(c.Input["photo"])[key] = val
			reject(t, f, f.Request(), c, core.Invalid("photo"))
		}
	}
	c := upload(dst, true)
	delete(c.Input, "photo")
	reject(t, f, f.Request(), c, core.Invalid("photo"))
	c = upload(dst, true)
	c.Input["mime"] = "application/pdf"
	reject(t, f, f.Request(), c, core.Invalid("file"))
	reject(t, f, f.Request(), upload(nil, true), core.Invalid("target"))
}

func TestAttachmentDestinationsIncludeVirtualDaysButNeverForeignTargets(t *testing.T) {
	f := fixture()
	for _, date := range []string{firstDay, "2026-12-03"} {
		add(t, f, upload(target("day", date), true))
	}
	for _, date := range []string{"2026-11-30", "2026-12-04"} {
		reject(t, f, f.Request(), upload(target("day", date), true), &core.Error{Code: core.NotFound})
	}
	for _, dst := range []core.Data{target("day", "2026-02-29"), target("book", ".."), target("booking", core.NewID()), target("expense", core.NewID())} {
		reject(t, f, f.Request(), upload(dst, true), core.Invalid("target"))
	}
	for _, dst := range []core.Data{target("day", firstDay), target("book", f.BookID), target("expense", "."), {"type": "item", "id": core.NewID(), "extra": 1}} {
		reject(t, f, f.Request(), upload(dst, false), core.Invalid("target"))
	}
	for _, kind := range []string{"item", "booking", "book", "expense"} {
		r := f.Seed(kind, "", core.Data{})
		r.BookID = core.NewID()
		f.Image.Records[r.Key] = r
		reject(t, f, f.Request(), upload(target(kind, r.ID), kind == "book"), &core.Error{Code: core.NotFound})
	}
	for _, kind := range []string{"stay", "sight"} {
		item := f.Seed("item", "", core.Data{"type": kind})
		c := upload(target("item", item.ID), true)
		add(t, f, c)
		core.Object(c.Input["photo"])["origin"] = "ai_generated"
		reject(t, f, f.Request(), c, core.Rule("photo_origin_restricted"))
	}
}
