package server

import (
	"crypto/rand"
	"net/http"
	"strings"
	"testing"
)

func TestPublicHeadersSurviveSPARoutingRawHandlersAndErrors(t *testing.T) {
	const path = "/api/v1/public/books/{token}"
	token := rand.Text()
	url := "/api/v1/public/books/" + token
	s, logs := newTestServer(t, staticRoot(t), nil, func(r *Routes) {
		r.Handle("GET", path, func(*http.Request) (Result, error) { return Result{Body: map[string]bool{"ok": true}}, nil })
		r.HandleRaw("GET", path+"/photos/{photo_id}", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Referrer-Policy", "origin")
			w.WriteHeader(200)
		}), Limits{})
		r.Handle("GET", path+"/fail", func(*http.Request) (Result, error) { panic("sample failure") })
	})
	for _, tc := range []struct {
		method, url string
		status      int
	}{
		{"GET", "/s/" + token, 200}, {"HEAD", "/s/" + token, 200}, {"GET", "/s/" + token + ".txt", 404},
		{"GET", url, 200}, {"GET", url + "/photos/1", 200}, {"POST", url, 405}, {"GET", url + "/missing", 404}, {"GET", url + "/fail", 500},
		{"GET", "/%73/" + token, 200}, {"GET", "/api/v1/%70ublic/books/" + token, 200},
	} {
		w := request(s, tc.method, tc.url)
		resp := w.Result()
		if err := resp.Body.Close(); err != nil {
			t.Fatal(err)
		}
		h := resp.Header
		if resp.StatusCode != tc.status || h.Get("X-Robots-Tag") != "noindex" || h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("status %d, want %d and public headers", resp.StatusCode, tc.status)
		}
	}
	large := sendBody(t, s, "GET", url, maxBody+1, false)
	if large.Code != 413 || large.Header().Get("X-Robots-Tag") != "noindex" || large.Header().Get("Cache-Control") != "no-store" || large.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error("missing public policy on early errors")
	}
	if strings.Contains(logs.String(), token) {
		t.Error("share token in logs")
	}
	for _, other := range []string{"/", "/settings", "/api/v1/healthz", "/api/v1/publicity"} {
		w := request(s, "GET", other)
		if w.Header().Get("X-Robots-Tag") != "" || w.Header().Get("Referrer-Policy") != "" {
			t.Error("public policy applied outside share routes")
		}
	}
}
