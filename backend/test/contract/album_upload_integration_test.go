//go:build integration

package contract_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (s *b8Site) absent(t *testing.T, path string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		file, err := s.files.Album.Files.OpenAlbum(t.Context(), album.Key{ID: b8ID(path), Book: s.book, Part: part}, 0, -1)
		if !errors.Is(err, fs.ErrNotExist) {
			if file != nil {
				_ = file.Close()
			}
			t.Fatalf("unexpected object for %s or storage error %T", part, err)
		}
	}
}

func TestB8InterruptedUploadAndSafeRetries(t *testing.T) {
	for _, storage := range []string{"local", "s3"} {
		t.Run(storage, func(t *testing.T) {
			s := b8Book(t)
			if storage == "s3" {
				s.files.Album.Files = b8S3(t)
			}
			data := b4CameraJPEG(t)
			path := s.register(t, data, "雾川.jpg", nil)
			duplicate := func(state string) {
				t.Helper()
				in := b8Input(data, "星原.jpg", object{"date": "2099-01-02"})
				r := s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, in), 200)
				wantFields(t, r.body, object{"id": b8ID(path), "state": state, "filename": "雾川.jpg", "date": nil})
			}
			duplicate("uploading")
			complete := func(status int) reply { return s.call(t, s.who, "completeAlbumPhoto", path, "", status) }
			wantProblem(t, complete(422), "checksum_mismatch", nil)
			corrupt := bytes.Clone(data)
			corrupt[len(data)-1] ^= 1
			for _, bad := range [][]byte{nil, data[:len(data)/2], append(bytes.Clone(data), 0), corrupt} {
				wantProblem(t, s.put(t, path, bad, false, 422), "checksum_mismatch", nil)
				s.absent(t, path, album.Original)
				wantProblem(t, complete(422), "checksum_mismatch", nil)
			}
			s.put(t, path, data, false, 204)
			s.put(t, path, data, false, 204)
			wantFields(t, complete(200).body, object{"state": "ready", "version": 2})
			s.put(t, path, corrupt, false, 204)
			wantFields(t, complete(200).body, object{"state": "ready", "version": 2})
			duplicate("ready")
			if !bytes.Equal(data, s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes()) {
				t.Fatal("retry replaced original")
			}
			activity := rowsOf(t, s.call(t, s.who, "listAlbumActivity", s.book, "", 200).body, "items", 1)
			wantFields(t, activity[0], object{"count": 1, "member_id": s.member})
			s.call(t, s.who, "deleteAlbumPhoto", path, "", 200, "If-Match", `"2"`)
			duplicate("deleted")
			wantFields(t, s.call(t, s.who, "getAlbum", s.book, "", 200).body, object{"total": 0, "used_bytes": len(data)})
			wantFields(t, s.call(t, s.who, "restoreAlbumPhoto", path, "", 200, "If-Match", `"3"`).body, object{"version": 4, "state": "ready"})
			duplicate("ready")
		})
	}
}

func TestB8VideoRefusalCancellationAndCleanup(t *testing.T) {
	s := b8Book(t)
	fake := []byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00mp41mp42")
	register := func(in object, status int) reply {
		return s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, in), status)
	}
	for _, in := range []object{b8Input(fake, "雾川.MoV", nil), b8Input(fake, "雾川.jpg", object{"declared_mime": "video/mp4"})} {
		wantProblem(t, register(in, 422), "video_not_supported", nil)
	}
	path := s.register(t, fake, "雾川.jpg", object{"declared_mime": "image/jpeg"})
	wantProblem(t, s.put(t, path, fake, false, 422), "video_not_supported", nil)
	s.absent(t, path, album.Original)
	s.call(t, s.who, "deleteAlbumPhoto", path, "", 204, "If-Match", `"1"`)
	wantFields(t, s.call(t, s.who, "getAlbum", s.book, "", 200).body, object{"used_bytes": 0})
	file := b4CameraJPEG(t)
	path = s.register(t, file, "雾川.jpg", nil)
	s.put(t, path, file, false, 204)
	s.put(t, path, file, true, 204)
	s.call(t, s.who, "deleteAlbumPhoto", path, "", 409, "If-Match", `"2"`)
	s.call(t, s.who, "deleteAlbumPhoto", path, "", 204, "If-Match", `"1"`)
	s.call(t, s.who, "getAlbumPhoto", path, "", 404)
	fresh := s.register(t, file, "雾川.jpg", nil)
	if fresh == path {
		t.Fatal("cancelled reservation reused")
	}
	s.put(t, fresh, file, false, 204)
	_, err := s.pool.Exec(t.Context(), `UPDATE album_photos SET created_at=now()-interval '25 hours' WHERE id=$1`, b8ID(fresh))
	testdb.Require(t, err)
	removed := s.upload(t, b4PNG(t).file, "星原.png", nil)
	s.process(t)
	s.call(t, s.who, "deleteAlbumPhoto", removed, "", 200, "If-Match", `"2"`)
	_, err = s.pool.Exec(t.Context(), `UPDATE album_photos SET deleted_at=now()-interval '31 days' WHERE id=$1`, b8ID(removed))
	testdb.Require(t, err)
	s.call(t, s.who, "restoreAlbumPhoto", removed, "", 404, "If-Match", `"3"`)
	for range 2 {
		testdb.Require(t, s.files.Album.Clean(t.Context()))
	}
	for _, key := range []string{path, fresh, removed} {
		s.absent(t, key, album.Original, album.Thumb, album.Preview)
	}
	wantFields(t, s.call(t, s.who, "getAlbum", s.book, "", 200).body, object{"used_bytes": 0, "total": 0})
}

func TestB8QuotaSerializesConcurrentReservations(t *testing.T) {
	s := b8Book(t)
	s.files.Album.Quota = 10
	s.files.Album.Max = 6
	large := s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, b8Input(make([]byte, 7), "星原.jpg", nil)), 413)
	wantFields(t, obj(t, obj(t, large.body["error"])["details"]), object{"limit_bytes": 6, "size": 7})
	const n = 12
	var wg sync.WaitGroup
	start := make(chan struct{})
	responses := make([]*httptest.ResponseRecorder, n)
	for i := range n {
		in := ledgerInput(t, b8Input([]byte{byte(i), 1, 2, 3, 4}, "雾川.png", nil))
		req := s.request(t, s.who, "registerAlbumPhoto", s.book, in)
		responses[i] = httptest.NewRecorder()
		wg.Go(func() {
			<-start
			s.handler.ServeHTTP(responses[i], req)
		})
	}
	close(start)
	wg.Wait()
	var accepted int
	for _, w := range responses {
		if w.Code == 201 {
			s.check(t, "registerAlbumPhoto", w, 201)
			accepted++
			continue
		}
		r := s.check(t, "registerAlbumPhoto", w, 409)
		wantProblem(t, r, "album_full", object{"limit_bytes": float64(10), "used_bytes": float64(10)})
	}
	if accepted != 2 {
		t.Fatalf("admitted %d reservations, want two", accepted)
	}
	wantFields(t, s.call(t, s.who, "getAlbum", s.book, "", 200).body, object{"used_bytes": 10, "total": 0})
}

type b8Disconnect struct{}

func (b8Disconnect) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestB8ConnectionBreakBeforeContentLengthLeavesNoPartialObject(t *testing.T) {
	for _, storage := range []string{"local", "s3"} {
		t.Run(storage, func(t *testing.T) {
			s := b8Book(t)
			if storage == "s3" {
				s.files.Album.Files = b8S3(t)
			}
			data := bytes.Repeat([]byte("星原"), 32<<10)
			path := s.register(t, data, "星原.raw", nil)
			req := s.request(t, s.who, "uploadAlbumContent", path, "", "Content-Type", "application/octet-stream")
			req.ContentLength = int64(len(data))
			req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data[:len(data)/2]), b8Disconnect{}))
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, req)
			wantProblem(t, s.check(t, "uploadAlbumContent", w, 422), "checksum_mismatch", nil)
			s.absent(t, path, album.Original)
			s.put(t, path, data, false, 204)
			s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
			if !bytes.Equal(data, s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes()) {
				t.Fatal("partial upload survived retry")
			}
		})
	}
}

type b8DeleteFailure struct{ album.Files }

func (b8DeleteFailure) DeleteAlbum(context.Context, album.Key) error { return fs.ErrPermission }

func TestB8CleanupRetainsWorkAcrossObjectStoreFailure(t *testing.T) {
	s := b8Book(t)
	original := s.files.Album.Files
	data := b4PNG(t).file
	path := s.register(t, data, "星原.png", nil)
	s.put(t, path, data, false, 204)
	s.call(t, s.who, "deleteAlbumPhoto", path, "", 204, "If-Match", `"1"`)
	s.files.Album.Files = b8DeleteFailure{original}
	if err := s.files.Album.Clean(t.Context()); !errors.Is(err, fs.ErrPermission) {
		t.Fatal("cleanup did not report storage failure")
	}
	tag, err := s.pool.Exec(t.Context(), "UPDATE album_cleanup SET retry_at=now() WHERE photo_id=$1", b8ID(path))
	testdb.Require(t, err)
	if tag.RowsAffected() != 1 {
		t.Fatal("lost durable retry after failed delete")
	}
	s.files.Album.Files = original
	testdb.Require(t, s.files.Album.Clean(t.Context()))
	s.absent(t, path, album.Original)
	var n int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM album_cleanup").Scan(&n))
	if n != 0 {
		t.Fatal("successful retry was not acknowledged")
	}
}

func TestB8CompetingUploadAndConcurrentCompletion(t *testing.T) {
	s := b8Book(t)
	data := b4PNG(t).file
	path := s.register(t, data, "雾川.png", nil)
	err := s.files.Album.DB.AlbumLock(t.Context(), b8ID(path), func(context.Context) error {
		r := s.put(t, path, data, false, 429)
		wantProblem(t, r, "upload_in_progress", nil)
		if r.header.Get("Retry-After") != "5" {
			t.Fatal("missing upload retry guidance")
		}
		return nil
	})
	testdb.Require(t, err)
	s.put(t, path, data, false, 204)
	var wg sync.WaitGroup
	start := make(chan struct{})
	var responses [2]*httptest.ResponseRecorder
	for i := range responses {
		req := s.request(t, s.who, "completeAlbumPhoto", path, "")
		responses[i] = httptest.NewRecorder()
		wg.Go(func() { <-start; s.handler.ServeHTTP(responses[i], req) })
	}
	close(start)
	wg.Wait()
	for _, w := range responses {
		wantFields(t, s.check(t, "completeAlbumPhoto", w, 200).body, object{"id": b8ID(path), "state": "ready", "version": 2})
	}
	var n int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT sum(count) FROM album_activity WHERE book_id=$1", s.book).Scan(&n))
	if n != 1 {
		t.Fatal("double publication")
	}
}

func TestB8CleanupAdvancesAcrossExpiredBatches(t *testing.T) {
	s := b8Book(t)
	const count = 203
	_, err := s.pool.Exec(t.Context(), `INSERT INTO album_photos(id,book_id,uploaded_by_member_id,uploaded_by_user_id,updated_by_member_id,filename,size,sha256,created_at)
 SELECT gen_random_uuid(),book_id,entity_key::uuid,(data->>'_user_id')::uuid,entity_key::uuid,'雾川.raw',100,lpad(to_hex(i),64,'0'),now()-interval '25 hours'
 FROM tp_members CROSS JOIN generate_series(1,$3::integer) AS i WHERE book_id=$1 AND entity_key=$2`, s.book, s.member, count)
	testdb.Require(t, err)
	removed := 0
	testdb.Require(t, s.files.Album.DB.AlbumClean(t.Context(), func(_ context.Context, p album.Photo) error {
		if p.Book != s.book {
			t.Fatal("wrong cleanup scope")
		}
		removed++
		return nil
	}))
	var n int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT used_bytes FROM album_usage WHERE book_id=$1", s.book).Scan(&n))
	if n != 0 || removed != count {
		t.Fatalf("usage %d and %d removals", n, removed)
	}
}
