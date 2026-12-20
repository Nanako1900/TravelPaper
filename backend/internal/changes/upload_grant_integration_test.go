//go:build integration

package changes_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/blob"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

// Interleave a second writer after a real disk write but before adoption.
type grantObjects struct {
	object.Store
	onPut      func()
	puts, gets int
	key        string
}

func grantDisk(t *testing.T) *grantObjects {
	t.Helper()
	store, err := blob.OpenLocal(filepath.Join(t.TempDir(), "files"))
	testdb.Require(t, err)
	return &grantObjects{Store: store}
}

func (o *grantObjects) Put(ctx context.Context, key string, data []byte) error {
	if err := o.Store.Put(ctx, key, data); err != nil {
		return err
	}
	o.puts++
	o.key = key
	if o.onPut != nil {
		o.onPut()
	}
	return nil
}

func (o *grantObjects) Get(ctx context.Context, key string) ([]byte, error) {
	o.gets++
	return o.Store.Get(ctx, key)
}

func grantUpload(t *testing.T, f *openingFixture) (changes.Request, attachments.Upload) {
	t.Helper()
	f.create(t, "book")
	attachments.Register(f.engine)
	ai, err := f.store.ResolveToken(t.Context(), f.digest)
	testdb.Require(t, err)
	var b bytes.Buffer
	testdb.Require(t, png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 3))))
	req := changes.Request{Actor: ai, BookID: ai.Connection.BookIDs[0]}
	return req, attachments.Upload{
		Filename: "星原.png", Declared: "image/png", Data: b.Bytes(),
		Photo: core.Data{"origin": "own"}, Target: core.Data{"type": "day", "id": "2026-12-01"},
	}
}

func checkGrantResponse(t *testing.T, err error, want core.Code, status int) {
	t.Helper()
	p := expect(t, err, want, "")
	got, wire := server.PublicError(err)
	_, sent := core.Object(wire["details"])["current"]
	t.Logf("status=%d code=%s current=%t", got, p.Code, sent)
	if got != status || wire["code"] != want || sent != (status == 409) {
		t.Fatal("unexpected public error or current entity")
	}
	if want == core.VersionConflict {
		current := core.Object(p.Current)
		if current.String("title") != "星原" || value(t, current["version"]) != 2 {
			t.Fatal("authorized writer lost the current book")
		}
	} else if p.Current != nil {
		t.Fatal("stale connection saw current book data")
	}
}

func TestUploadGrantConflictAfterPut(t *testing.T) {
	for _, tc := range []struct {
		name   string
		patch  core.Data
		want   core.Code
		status int
	}{
		{"authorized", nil, core.VersionConflict, 409},
		{"disconnected", nil, core.Unauthenticated, 401},
		{"read only", core.Data{"access": "read", "can_create_books": false}, core.Forbidden, 403},
		{"book removed", core.Data{"book_ids": []string{}}, core.Forbidden, 403},
		{"confirmation required", core.Data{"hold_changes": true}, core.Forbidden, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := openingDB(t, false)
			req, photo := grantUpload(t, f)
			ctx := t.Context()
			patch := changes.Command{Name: "patchBook", Target: req.BookID, Version: new(int64(1)), Input: core.Data{"title": "雾川"}}
			objects := grantDisk(t)
			objects.onPut = func() {
				if tc.want == core.Unauthenticated {
					testdb.Require(t, f.store.DeleteConnection(ctx, f.owner.UserID, req.Actor.AIConnectionID, 2))
				} else if tc.patch != nil {
					_, err := f.store.PatchConnection(ctx, f.owner.UserID, req.Actor.AIConnectionID, 2, tc.patch)
					testdb.Require(t, err)
				}
				peer := patch
				peer.Input = core.Data{"title": "星原"}
				_, err := f.engine.Execute(ctx, changes.Request{Actor: f.owner, BookID: req.BookID}, peer)
				testdb.Require(t, err)
			}
			s := attachments.New(f.engine, objects, slog.New(slog.DiscardHandler))
			result, err := s.ApplyWithPhotos(ctx, req, []changes.Command{patch, {Name: "addPhoto"}}, "", map[int]attachments.Upload{1: photo})
			checkGrantResponse(t, err, tc.want, tc.status)
			_, err = objects.Store.Get(ctx, objects.key)
			if result.Body != nil || result.GroupID != "" || objects.puts != 1 || !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("failed batch returned a receipt or leaked the staged object")
			}
			testdb.Require(t, f.engine.Read(ctx, f.owner, req.BookID, func(v *changes.View) error {
				if v.Book().Data.String("title") != "星原" || v.Book().Version != 2 || len(v.List("attachment")) != 0 {
					t.Fatal("conflicted batch changed the book")
				}
				return nil
			}))
		})
	}
}

func TestUploadGrantCoversObjectRetriesAndReplay(t *testing.T) {
	f := openingDB(t, false)
	req, photo := grantUpload(t, f)
	ctx := t.Context()
	objects := grantDisk(t)
	s := attachments.New(f.engine, objects, slog.New(slog.DiscardHandler))
	upload := func(key string) (changes.Result, error) {
		request := req
		request.IdempotencyKey = key
		return s.Upload(ctx, request, true, func() (attachments.Upload, error) { return photo, nil })
	}
	first, err := upload("photo")
	testdb.Require(t, err)
	again, err := upload("photo")
	testdb.Require(t, err)
	id := core.Object(first.Body).String("id")
	if !core.ValidID(id) || core.Object(again.Body).String("id") != id || first.GroupID != again.GroupID || objects.puts != 1 || objects.gets != 0 {
		t.Fatal("authorized retry did not reuse the original receipt")
	}
	testdb.Require(t, f.store.DeleteConnection(ctx, f.owner.UserID, req.Actor.AIConnectionID, 2))
	for _, key := range []string{"photo", "duplicate"} {
		t.Run(key, func(t *testing.T) {
			result, retryErr := upload(key)
			p := expect(t, retryErr, core.Unauthenticated, "")
			if p.Current != nil || result.Body != nil || result.GroupID != "" || objects.gets != 0 || objects.puts != 1 {
				t.Fatal("revoked request obtained a receipt or retried storage I/O")
			}
		})
	}
	_, err = objects.Store.Get(ctx, objects.key)
	testdb.Require(t, err)
	testdb.Require(t, f.engine.Read(ctx, f.owner, req.BookID, func(v *changes.View) error {
		if files := v.List("attachment"); len(files) != 1 || files[0].ID != id || files[0].Data.String("_object") != objects.key {
			t.Fatal("revocation changed the original attachment")
		}
		return nil
	}))
}

func TestUploadGrantBetweenLastCheckAndFirstStore(t *testing.T) {
	f := openingDB(t, false)
	req, photo := grantUpload(t, f)
	ctx := t.Context()
	patch := changes.Command{Name: "patchBook", Target: req.BookID, Version: new(int64(1)), Input: core.Data{"title": "雾川"}}
	ops := []changes.Command{patch, {Name: "addPhoto"}}
	check := f.engine.UploadPreflight(req, ops, "", func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		_, err := ed.Create("attachment", "", core.Data{"role": "photo", "target": photo.Target}, "")
		return changes.Result{}, err
	})
	testdb.Require(t, check(ctx))
	// Simulate a disconnect and a peer edit during the last fetch. Supply
	// the already downloaded bytes, with no more preflight calls before commit.
	testdb.Require(t, f.store.DeleteConnection(ctx, f.owner.UserID, req.Actor.AIConnectionID, 2))
	patch.Input = core.Data{"title": "星原"}
	_, err := f.engine.Execute(ctx, changes.Request{Actor: f.owner, BookID: req.BookID}, patch)
	testdb.Require(t, err)
	objects := grantDisk(t)
	s := attachments.New(f.engine, objects, slog.New(slog.DiscardHandler))
	result, err := s.ApplyWithPhotos(ctx, req, ops, "", map[int]attachments.Upload{1: photo})
	checkGrantResponse(t, err, core.Unauthenticated, 401)
	if objects.puts != 0 || objects.gets != 0 || result.Body != nil || result.GroupID != "" {
		t.Fatal("revoked batch reached object storage or returned a receipt")
	}
}

func TestUploadGrantPreservesExistingScopeDenials(t *testing.T) {
	f := openingDB(t, false)
	req, _ := grantUpload(t, f)
	ctx := t.Context()
	_, err := f.store.PatchConnection(ctx, f.owner.UserID, req.Actor.AIConnectionID, 2, core.Data{"book_ids": []string{}})
	testdb.Require(t, err)
	req.Actor, err = f.store.ResolveToken(ctx, f.digest)
	testdb.Require(t, err)
	_, err = f.engine.Execute(ctx, req, changes.Command{Name: "patchBook", Target: req.BookID, Version: new(int64(1)), Input: core.Data{"title": "雾川"}})
	_ = expect(t, err, core.NotFound, "")
}
