//go:build integration

package contract_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (s *b8Site) selectFiles(t *testing.T, status int, paths ...string) string {
	t.Helper()
	ids := make([]string, len(paths))
	for i, p := range paths {
		ids[i] = b8ID(p)
	}
	body := ledgerInput(t, object{"ids": ids})
	result := s.call(t, s.who, "createAlbumDownload", s.book, body, status)
	if status != 201 {
		return ""
	}
	stamp, err := time.Parse(time.RFC3339Nano, textField(t, result.body, "expires_at"))
	if err != nil || time.Until(stamp) < 4*time.Minute || time.Until(stamp) > 6*time.Minute {
		t.Fatal("unexpected selection lifetime")
	}
	return s.book + "?selection=" + textField(t, result.body, "selection")
}

func (s *b8Site) download(t *testing.T, query string, want int) []*zip.File {
	t.Helper()
	w := s.get(t, "downloadAlbum", query, 200)
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(z.File) != want || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("wrong ZIP, file count or cache policy")
	}
	return z.File
}

func TestB8SelectionBoundToSessionBookUserAndConsumedByGET(t *testing.T) {
	s := b8Book(t)
	peer, _ := itineraryPeer(t, s.site, s.who, s.book)
	data := b4CameraJPEG(t)
	p := s.upload(t, data, "雾川.jpg", nil)
	other := s.upload(t, b4PNG(t).file, "星原.png", nil)
	selection := s.selectFiles(t, 201, p)
	s.selectFiles(t, 400, p, p)
	pending := s.register(t, []byte{1}, "雾川.gif", nil)
	s.selectFiles(t, 404, p, pending)
	s.selectFiles(t, 404, p, s.book+"/"+core.NewID())
	s.call(t, peer, "downloadAlbum", selection, "", 404)
	same := s.login(t, "阿树")
	s.call(t, same, "downloadAlbum", selection, "", 404)
	another := s.call(t, s.who, "createBook", "", b8Trip, 201)
	s.call(t, s.who, "downloadAlbum", strings.Replace(selection, s.book, textField(t, another.body, "id"), 1), "", 404)
	head := s.request(t, s.who, "downloadAlbum", selection, "")
	head.Method = "HEAD"
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, head)
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal("invalid HEAD")
	}
	invalid := s.request(t, s.who, "downloadAlbum", selection+"&unsorted=false", "")
	w = httptest.NewRecorder()
	s.handler.ServeHTTP(w, invalid)
	if w.Code != 400 {
		t.Fatal("accepted mixed selection and filters")
	}
	z := s.download(t, selection, 1)
	if z[0].Name != "未归类/阿树/雾川.jpg" {
		t.Fatal("unexpected selected file")
	}
	r, err := z[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if e := r.Close(); e != nil || err != nil || !bytes.Equal(got, data) {
		t.Fatal("ZIP changed original")
	}
	s.call(t, s.who, "downloadAlbum", selection, "", 404)
	_, ticket, _ := strings.Cut(selection, "=")
	if strings.Contains(s.logs.String(), ticket) {
		t.Fatal("ticket appeared in logs")
	}
	expired := s.selectFiles(t, 201, p)
	_, err = s.pool.Exec(t.Context(), "UPDATE album_downloads SET expires_at=now()-interval '1 second'")
	testdb.Require(t, err)
	s.call(t, s.who, "downloadAlbum", expired, "", 404)
	testdb.Require(t, s.files.Album.Clean(t.Context()))
	unsigned := s.selectFiles(t, 201, p, other)
	s.call(t, s.who, "deleteAlbumPhoto", other, "", 200, "If-Match", `"2"`)
	s.call(t, s.who, "downloadAlbum", unsigned, "", 404)
	s.call(t, s.who, "archiveBook", s.book, "", 200, "If-Match", `"1"`)
	s.download(t, s.selectFiles(t, 201, p), 1)
	wantProblem(t, s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, b8Input(data, "雾川.jpg", nil)), 409), "book_archived", nil)
}

func TestB8FilteredZIPAndAccountLock(t *testing.T) {
	s := b8Book(t)
	peer, member := itineraryPeer(t, s.site, s.who, s.book)
	other := &b8Site{s.site, peer, s.book, member}
	const stamp = "2099-01-02T02:03:04Z"
	item := s.call(t, s.who, "createItem", s.book, `{"date":"2099-01-02","title":"星原/雾川"}`, 201)
	id := textField(t, item.body, "id")
	p := s.upload(t, []byte{1}, "星原.jpg", object{"taken_at": stamp, "item_id": id})
	s.upload(t, []byte{2}, "星原.jpg", object{"taken_at": stamp, "item_id": id})
	other.upload(t, []byte{1}, "星原.jpg", object{"date": "2099-01-02"})
	other.upload(t, []byte{3}, "雾川.jpg", nil)
	s.register(t, []byte{4}, "星原.jpg", nil)
	all := s.download(t, s.book, 4)
	for i, want := range []string{"第2天 01-02/星原_雾川/阿树/星原.jpg", "第2天 01-02/星原_雾川/阿树/星原 (2).jpg", "第2天 01-02/小禾/星原.jpg", "未归类/小禾/雾川.jpg"} {
		if all[i].Name != want || i < 2 && (all[i].Modified.UTC().Format(time.RFC3339) != stamp || all[i].Modified.Hour() != 11) {
			t.Errorf("unexpected ZIP name or time at index %d", i)
		}
	}
	for filter, n := range map[string]int{"date=2099-01-02": 3, "item_id=" + id: 2, "member_id=" + member: 2, "unsorted=true": 1, "date=2099-01-02&member_id=" + s.member: 2} {
		s.download(t, s.book+"?"+filter, n)
	}
	ticket := s.selectFiles(t, 201, p)
	var uid string
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT data->>'_user_id' FROM tp_members WHERE book_id=$1 AND entity_key=$2`, s.book, s.member).Scan(&uid))
	// Simulate another live request in another replica sharing this database.
	before := s.pool.Stat().AcquiredConns()
	err := s.files.Album.DB.AlbumLock(t.Context(), "zip:"+uid, func(context.Context) error {
		if s.pool.Stat().AcquiredConns() > before {
			t.Fatal("idle ZIP held a database connection")
		}
		wantProblem(t, s.call(t, s.who, "downloadAlbum", ticket, "", 409), "download_in_progress", nil)
		other.download(t, s.book, 4)
		return nil
	})
	testdb.Require(t, err)
	s.download(t, ticket, 1)
	var n int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM album_downloads").Scan(&n))
	if n != 0 {
		t.Fatalf("unexpected live tickets: %d", n)
	}
}

func TestB8SelectionLimitPerAccountAndRecovery(t *testing.T) {
	s := b8Book(t)
	p := s.upload(t, []byte{1}, "星原.jpg", nil)
	var ticket string
	tickets := map[string]bool{}
	for range 10 {
		ticket = s.selectFiles(t, 201, p)
		_, code, _ := strings.Cut(ticket, "=")
		raw, err := base64.RawURLEncoding.Strict().DecodeString(code)
		if err != nil || len(raw) != 32 || tickets[code] {
			t.Fatal("invalid selection nonce")
		}
		tickets[code] = true
	}
	same := s.login(t, "阿树")
	second := s.call(t, same, "createBook", "", b8Trip, 201)
	other := &b8Site{s.site, same, textField(t, second.body, "id"), textField(t, second.body, "me")}
	o := other.upload(t, []byte{2}, "雾川.jpg", nil)
	denied := s.call(t, same, "createAlbumDownload", other.book, ledgerInput(t, object{"ids": []string{b8ID(o)}}), 429)
	wantProblem(t, denied, "download_limit", nil)
	if denied.header.Get("Retry-After") != "30" {
		t.Fatal("missing ticket retry guidance")
	}
	s.download(t, ticket, 1)
	other.selectFiles(t, 201, o)
}

func TestB8ZIPIncludesIDsOfMissingObjectsOnly(t *testing.T) {
	for _, store := range []string{"local", "s3"} {
		t.Run(store, func(t *testing.T) {
			s := b8Book(t)
			if store == "s3" {
				s.files.Album.Files = b8S3(t)
			}
			lost := s.upload(t, []byte{1}, "星原.raw", nil)
			data := b4PNG(t).file
			s.upload(t, data, "雾川.png", nil)
			err := s.files.Album.Files.DeleteAlbum(t.Context(), album.Key{Book: s.book, ID: b8ID(lost), Part: album.Original})
			testdb.Require(t, err)
			files := s.download(t, s.book, 2)
			for i, want := range []struct {
				name string
				b    []byte
			}{{"未归类/阿树/雾川.png", data}, {"missing.txt", []byte(b8ID(lost) + "\n")}} {
				f := files[i]
				if f.Name != want.name || f.Method != zip.Store {
					t.Fatal("wrong archive entry")
				}
				r, e := f.Open()
				if e != nil {
					t.Fatal(e)
				}
				got, e := io.ReadAll(r)
				if closeErr := r.Close(); e != nil || closeErr != nil || !bytes.Equal(got, want.b) {
					t.Fatal("wrong surviving file or missing manifest")
				}
			}
		})
	}
}
