package bookexport_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/bookexport"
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
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

const first, last = "2026-12-30", "2026-12-31"

type trip struct {
	*testkit.Fixture
	peer    changes.Request
	objects map[string][]byte
}

func example() *trip {
	f := testkit.New()
	f.Now = time.Date(2026, 12, 30, 1, 0, 0, 0, time.UTC)
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "timezone": "UTC", "archived": false,
		"start_date": first, "end_date": last, "local_currency": "JPY", "settle_currency": "CNY", "cover_photo_id": nil, "pending_deletion": nil})
	peer := changes.Request{BookID: f.BookID, Actor: core.Actor{Via: core.Web, UserID: core.NewID()}}
	member := f.Seed("member", "", core.Data{"name": "小禾", "order": 2, "color": 1, "status": "active", "_user_id": peer.Actor.UserID})
	peer.Actor.MemberID = member.ID
	for _, register := range []func(*changes.Engine){books.Register, members.Register, book.Register, days.Register,
		itinerary.Register, legs.Register, bookings.Register, expenses.Register, payments.Register, attachments.Register, history.Register} {
		register(f.Engine)
	}
	return &trip{Fixture: f, peer: peer, objects: make(map[string][]byte)}
}

func ai(r changes.Request) changes.Request {
	r.Actor.Via, r.Actor.AIConnectionID = core.MCP, core.NewID()
	r.Actor.Connection = &core.Connection{BookIDs: []string{r.BookID}, Write: true, ClientName: "团团"}
	return r
}

func number(n int64) *int64             { return &n }
func id(r changes.Result) string        { return core.Object(r.Body).String("id") }
func target(kind, key string) core.Data { return core.Data{"type": kind, "id": key} }

func (f *trip) run(t *testing.T, req changes.Request, c changes.Command) changes.Result {
	t.Helper()
	f.Now = f.Now.Add(time.Second)
	result, err := f.Engine.Execute(t.Context(), req, c)
	if err != nil || result.Status < 200 || result.Status > 204 {
		problem, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s returned %d, %v, %#v", c.Name, result.Status, err, problem)
	}
	return result
}

func (f *trip) create(t *testing.T, name string, d core.Data) string {
	t.Helper()
	return id(f.run(t, f.Request(), changes.Command{Name: name, Input: d}))
}

func (f *trip) snapshot(t *testing.T) string {
	t.Helper()
	return f.create(t, "createSnapshot", core.Data{"name": "示例之旅"})
}

func (f *trip) upload(t *testing.T, req changes.Request, dst core.Data, photo bool, content string) string {
	t.Helper()
	key := core.NewID()
	data := []byte("\xff\xd8\xff" + content)
	cmd := changes.Command{Name: "uploadAttachment", ObjectKey: key, ObjectChecks: map[string]bool{key: true},
		Input: core.Data{"filename": "雾川.jpg", "mime": "image/jpeg", "size": len(data), "_digest": strings.Repeat(strings.ReplaceAll(key, "-", ""), 2)}}
	if dst != nil {
		cmd.Input["target"] = dst
	}
	if photo {
		cmd.Name = "addPhoto"
		cmd.Input["photo"] = core.Data{"origin": "own", "source_name": "雾川", "author": "阿树", "license": "CC0", "source_url": "https://example.invalid/image"}
	}
	result := f.run(t, req, cmd)
	f.objects[key] = data
	return id(result)
}

func (f *trip) prepare(t *testing.T, req changes.Request) *bookexport.Archive {
	t.Helper()
	var a *bookexport.Archive
	err := f.Engine.ReadSnapshots(t.Context(), req.Actor, f.BookID, func(v *changes.View) error {
		var err error
		a, err = bookexport.Prepare(v)
		return err
	})
	if err != nil || a == nil {
		t.Fatalf("prepare archive: %v", err)
	}
	return a
}

func (f *trip) open(_ context.Context, row core.Record) (object.File, error) {
	raw, ok := f.objects[row.Data.String("_object")]
	if !ok || row.BookID != f.BookID || row.Kind != "attachment" || row.DeletedAt != nil {
		return object.File{}, fs.ErrNotExist
	}
	return object.File{MIME: "image/jpeg", Content: raw, Thumb: []byte("thumb")}, nil
}

func (f *trip) export(t *testing.T, req changes.Request) map[string][]byte {
	t.Helper()
	var b bytes.Buffer
	if err := f.prepare(t, req).Write(t.Context(), &b, f.open); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string][]byte)
	for _, entry := range zr.File {
		name := entry.Name
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || entries[name] != nil || !entry.Mode().IsRegular() {
			t.Fatalf("unsafe or duplicate ZIP entry %q", name)
		}
		file, openErr := entry.Open()
		if openErr != nil {
			t.Fatal(openErr)
		}
		data, readErr := io.ReadAll(io.LimitReader(file, object.MaxFileBytes+1))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || len(data) > object.MaxFileBytes {
			t.Fatalf("invalid ZIP entry %q: %v, %v", name, readErr, closeErr)
		}
		entries[name] = data
	}
	return entries
}

func decode(t *testing.T, data []byte) core.Data {
	t.Helper()
	var d core.Data
	if err := core.Decode(data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func rows(t *testing.T, d core.Data, key string) []core.Data {
	t.Helper()
	values, ok := d[key].([]any)
	if !ok {
		t.Fatalf("missing array %q", key)
	}
	out := make([]core.Data, len(values))
	for i, v := range values {
		out[i] = core.Object(v)
		if out[i] == nil {
			t.Fatalf("%s[%d] is not an object", key, i)
		}
	}
	return out
}

func find(t *testing.T, d core.Data, key, want string) core.Data {
	t.Helper()
	for _, row := range rows(t, d, key) {
		if row.String("id") == want {
			return row
		}
	}
	t.Fatalf("missing ID in %s", key)
	return nil
}

func same(t *testing.T, got, want any) {
	t.Helper()
	g, ge := json.Marshal(got)
	w, we := json.Marshal(want)
	if ge != nil || we != nil || !bytes.Equal(g, w) {
		t.Fatalf("got %s (%v), want %s (%v)", g, ge, w, we)
	}
}
