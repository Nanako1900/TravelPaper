//go:build integration

package contract_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestB4DownloadRejectsEscapedPathsAndStorageKeys(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, book)
	file := b4PNG(t).send(t, s, owner, "uploadAttachment", book, 201)
	key := b4Objects(t, s, 1)[0].Name()
	id := textField(t, file.body, "id")
	if key == id {
		t.Fatal("storage key publicly exposed")
	}
	for _, op := range []string{"getAttachment", "getAttachmentContent", "getAttachmentThumbnail"} {
		for _, value := range []string{"%2e%2e", "..%2F" + id, "%2F" + id, "%2F" + key, ".%2F" + id, "%2e%2e%5c" + id, "%2e%2e%252f" + id, key} {
			r := s.request(t, owner, op, book+"/"+id, "")
			r.RequestURI = strings.Replace(r.RequestURI, id, value, 1)
			parsed, err := url.ParseRequestURI(r.RequestURI)
			if err != nil {
				t.Fatal(err)
			}
			r.URL = parsed
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, r)
			out := s.check(t, op, w, 404)
			wantProblem(t, out, "not_found", nil)
			if out.header.Get("Location") != "" || out.header.Get("Content-Disposition") != "" {
				t.Fatal("unexpected redirect or file header")
			}
		}
		if op == "getAttachment" {
			continue
		}
		for _, tc := range []struct {
			who  browser
			id   string
			code int
		}{{owner, id, 200}, {peer, id, 404}, {peer, core.NewID(), 404}, {browser{}, id, 401}, {browser{}, core.NewID(), 401}} {
			r := s.request(t, tc.who, op, book+"/"+tc.id, "")
			r.Method = http.MethodHead
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, r)
			if w.Code != tc.code || w.Header().Get("X-Request-ID") == "" || (w.Header().Get("Content-Disposition") != "") != (tc.code == 200) || tc.code == 200 && w.Body.Len() != 0 {
				t.Fatalf("%s HEAD %d, want %d without file disclosure", op, w.Code, tc.code)
			}
		}
	}
	b4VisiblePNG(t, s, owner, book, file.body)
}
