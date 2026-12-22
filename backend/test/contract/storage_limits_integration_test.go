//go:build integration

package contract_test

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func quotaSite(t *testing.T, account, site, free string) *b8Site {
	t.Helper()
	env := map[string]string{"ENVIRONMENT": "test", "AUTH_MODE": "dev", "SESSION_SECRET": rand.Text() + rand.Text(),
		"DATABASE_URL": "postgres://localhost/travelpaper", "STORAGE_ACCOUNT_QUOTA_GB": account, "STORAGE_SITE_QUOTA_GB": site, "STORAGE_MIN_FREE_MB": free}
	cfg, err := config.Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	s := newSite(t, cfg)
	who := s.login(t, "阿树")
	book := s.call(t, who, "createBook", "", exampleBook, 201)
	return &b8Site{s, who, textField(t, book.body, "id"), textField(t, book.body, "me")}
}

// Reserve logical bytes without allocating the corresponding originals.
func fillAlbum(t *testing.T, s *b8Site, remaining int64) string {
	t.Helper()
	var last string
	for i := range 10 {
		n := int64(100_000_000)
		if i == 9 {
			n -= remaining
		}
		input := b8Input([]byte(fmt.Sprint(i)), "示例之旅.jpg", object{"size": n})
		photo := s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, input), 201)
		last = s.book + "/" + textField(t, photo.body, "id")
	}
	return last
}

func TestUploadQuotasCombineAlbumAndAttachmentAcrossBooks(t *testing.T) {
	for _, tc := range []struct{ limit, account, site string }{{"account", "1", "2"}, {"site", "2", "1"}} {
		t.Run(tc.limit, func(t *testing.T) {
			s := quotaSite(t, tc.account, tc.site, "1")
			who := s.who
			if tc.limit == "site" {
				who = s.login(t, "小禾")
			}
			book := textField(t, s.call(t, who, "createBook", "", exampleBook, 201).body, "id")
			file := b4PNG(t)
			first := file.send(t, s.site, who, "uploadAttachment", book, 201, "Idempotency-Key", "upload")
			size, err := strconv.ParseInt(fmt.Sprint(first.body["size"]), 10, 64)
			if err != nil || size < 1 {
				t.Fatal("missing sanitized file size")
			}
			last := fillAlbum(t, s, size)
			wantReplay(t, first, file.send(t, s.site, who, "uploadAttachment", book, 201, "Idempotency-Key", "upload"))
			extra := ledgerInput(t, b8Input([]byte{1}, "示例之旅.jpg", nil))
			wantRule(t, s.call(t, who, "registerAlbumPhoto", book, extra, 422), "storage_quota_exceeded")
			wantRule(t, file.send(t, s.site, who, "uploadAttachment", book, 422), "storage_quota_exceeded")
			b4Objects(t, s.site, 1)
			// A different uploader still has capacity under an account limit.
			if tc.limit == "account" {
				peer, _ := itineraryPeer(t, s.site, who, book)
				s.call(t, peer, "registerAlbumPhoto", book, extra, 201)
			}
			s.call(t, s.who, "deleteAlbumPhoto", last, "", 204, "If-Match", `"1"`)
			file.send(t, s.site, who, "uploadAttachment", book, 201)
		})
	}
}

func TestSiteQuotaSerializesConcurrentRegistrationsInDifferentBooks(t *testing.T) {
	s := quotaSite(t, "2", "1", "1")
	fillAlbum(t, s, 1)
	peer := s.login(t, "小禾")
	other := textField(t, s.call(t, peer, "createBook", "", exampleBook, 201).body, "id")
	data := ledgerInput(t, b8Input([]byte{1}, "示例之旅.jpg", nil))
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, tc := range []struct {
		who  browser
		book string
	}{{s.who, s.book}, {peer, other}} {
		req := s.request(t, tc.who, "registerAlbumPhoto", tc.book, data)
		go func() {
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, req)
			results <- w
		}()
	}
	first, second := <-results, <-results
	if second.Code == 201 {
		first, second = second, first
	}
	s.check(t, "registerAlbumPhoto", first, 201)
	wantRule(t, s.check(t, "registerAlbumPhoto", second, 422), "storage_quota_exceeded")
}

func TestLowFreeSpaceRefusesUploadsWithoutBlockingLedgerWrites(t *testing.T) {
	s := quotaSite(t, "1", "2", "9007199000")
	for _, op := range []string{"uploadAttachment", "registerAlbumPhoto"} {
		t.Run(op, func(t *testing.T) {
			var out reply
			if op == "registerAlbumPhoto" {
				out = s.call(t, s.who, op, s.book, ledgerInput(t, b8Input([]byte{1}, "示例之旅.jpg", nil)), 503)
			} else {
				out = b4PNG(t).send(t, s.site, s.who, op, s.book, 503)
			}
			wantFields(t, out.body, object{"error": object{"code": "unavailable", "message": "service unavailable", "details": object{}}})
			if out.header.Get("Retry-After") != "30" || out.header.Get("X-Change-Set") != "" {
				t.Fatal("missing storage retry time")
			}
		})
	}
	s.call(t, s.who, "createExpense", s.book, ledgerExpense, 201)
	b4Objects(t, s.site, 0)
}

func TestAlbumRechecksSpaceAfterRegistrationAndAllowsRetry(t *testing.T) {
	s := quotaSite(t, "1", "2", "1")
	data := b4CameraJPEG(t)
	path := s.register(t, data, "示例之旅.jpg", nil)
	s.files.SetLocalSpace(s.dir, 9_007_199_000_000_000)
	for _, preview := range []bool{false, true} {
		out := s.put(t, path, data, preview, 503)
		wantFields(t, out.body, object{"error": object{"code": "unavailable", "message": "service unavailable", "details": object{}}})
		if out.header.Get("Retry-After") != "30" {
			t.Fatal("low space must give the client a retry delay")
		}
	}
	b4Objects(t, s.site, 0)
	s.files.SetLocalSpace(s.dir, 1)
	s.put(t, path, data, false, 204)
	s.put(t, path, data, true, 204)
	// A successful original upload can still be replayed on a full disk.
	s.files.SetLocalSpace(s.dir, 9_007_199_000_000_000)
	s.put(t, path, data, false, 204)
	s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
}

func TestHeldUploadsReserveQuotaUntilDiscardAndChargeOnceAtApproval(t *testing.T) {
	file := b4PNG(t)
	size := int64(len(file.file))
	v := visitWithConfig(t, config.Config{UploadQuotas: capacity.Quotas{Account: size * 2, Site: size * 3}})
	v.holdEdits(t)
	hold := func() string {
		t.Helper()
		return v.book + "/" + v.held(t, "attach_file", b4SDKUpload(v.book, file))
	}
	one := hold()
	if hold() != one {
		t.Fatal("expected a single group with two pending creations")
	}
	b4Objects(t, v.site, 1)
	wantRule(t, file.send(t, v.site, v.owner, "uploadAttachment", v.book, 422), "storage_quota_exceeded")
	v.call(t, v.owner, "discardChangeSet", one, "", 200)
	two := hold()
	approved := v.call(t, v.owner, "confirmChangeSet", two, "", 200)
	wantFields(t, approved.body, object{"status": "applied", "op_count": 1})
	file.send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	refused := v.tool(t, "attach_file", b4SDKUpload(v.book, file), "rule_violation")
	wantFields(t, obj(t, refused["error"]), object{"details": object{"rule": "storage_quota_exceeded"}})
	// A private, byte-identical attachment from a different account fits
	// its own account allowance but cannot bypass the site-wide limit.
	file.send(t, v.site, v.peer, "uploadAttachment", v.book, 201)
	wantRule(t, file.send(t, v.site, v.peer, "uploadAttachment", v.book, 422), "storage_quota_exceeded")
}

func TestBackgroundPreviewsRespectLocalFreeSpaceAndRetry(t *testing.T) {
	for _, kind := range []string{"original", "client fallback"} {
		t.Run(kind, func(t *testing.T) {
			s := b8Book(t)
			client := b4CameraJPEG(t)
			var path string
			if kind == "original" {
				path = s.upload(t, client, "示例之旅.jpg", nil)
			} else {
				path = s.upload(t, []byte("\x00\x00\x00\x10ftypheic\x00\x00\x00\x00"), "示例之旅.heic", object{"width": 4032, "height": 3024})
				s.put(t, path, client, true, 204)
			}
			s.files.SetLocalSpace(s.dir, 9_007_199_000_000_000)
			worked, err := s.files.Album.Process(t.Context())
			if !worked || !errors.Is(err, core.ErrStorageUnavailable) {
				t.Fatalf("expected a retryable disk refusal, got worked=%t, err=%T", worked, err)
			}
			if kind == "original" {
				s.absent(t, path, album.Preview)
			}
			s.absent(t, path, album.Thumb)
			wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "pending", "needs_client_preview": false})
			s.files.SetLocalSpace(s.dir, 1)
			if _, err = s.pool.Exec(t.Context(), "UPDATE album_photos SET preview_after=now() WHERE id=$1", b8ID(path)); err != nil {
				t.Fatal(err)
			}
			s.process(t)
			wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "ready", "needs_client_preview": false})
		})
	}
}
