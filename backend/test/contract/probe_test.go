package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

type panicReader struct{}

func (panicReader) Read([]byte) (int, error) { panic("read failed") }

func TestProbeResponsesMatchOpenAPI(t *testing.T) {
	d := load(t)
	offline := fakeDB{errors.New("database offline")}
	oversized := strings.Repeat("x", 1<<20+1)
	for _, tt := range []struct {
		path string
		db   fakeDB
		body io.Reader
		want int
	}{
		{"/api/v1/healthz", offline, nil, 200},
		{"/api/v1/readyz", fakeDB{}, nil, 200},
		{"/api/v1/readyz", offline, nil, 503},
		{"/api/v1/healthz", offline, iotest.ErrReader(io.ErrUnexpectedEOF), 400},
		{"/api/v1/readyz", fakeDB{}, iotest.ErrReader(io.ErrUnexpectedEOF), 400},
		{"/api/v1/healthz", offline, strings.NewReader(oversized), 413},
		{"/api/v1/readyz", fakeDB{}, strings.NewReader(oversized), 413},
		{"/api/v1/healthz", offline, panicReader{}, 500},
		{"/api/v1/readyz", fakeDB{}, panicReader{}, 500},
	} {
		t.Run(tt.path+"/"+strconv.Itoa(tt.want), func(t *testing.T) {
			s, err := server.New("", "", slog.New(slog.DiscardHandler), tt.db)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), "GET", tt.path, tt.body)
			s.Handler.ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d", w.Code, tt.want)
			}
			checkProbe(t, d, tt.path, w)
		})
	}
}

func TestMethodNotAllowedMatchesOpenAPI(t *testing.T) {
	d := load(t)
	s, err := server.New("", "", slog.New(slog.DiscardHandler), fakeDB{})
	if err != nil {
		t.Fatal(err)
	}
	routing := obj(t, d.root["x-routing-errors"])
	r, ref := d.resolve(t, obj(t, routing["405"]), "#/x-routing-errors/405")
	allow := obj(t, obj(t, r["headers"])["Allow"])
	for _, path := range []string{"/api/v1/healthz", "/api/v1/readyz"} {
		w := httptest.NewRecorder()
		s.Handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, nil))
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("POST %s returned %d with Allow %q", path, w.Code, w.Header().Get("Allow"))
		}
		if allow["required"] != true || allow["example"] != w.Header().Get("Allow") {
			t.Fatalf("405 must document the required Allow header, got %v", allow)
		}
		d.check(t, ref+"/headers/Allow/schema", w.Header().Get("Allow"))
		checkResponse(t, d, r, ref, w)
	}
}

func checkProbe(t *testing.T, d document, path string, w *httptest.ResponseRecorder) {
	t.Helper()
	status := strconv.Itoa(w.Code)
	if w.Code == http.StatusBadRequest || w.Code == http.StatusRequestEntityTooLarge {
		// The router rejects unreadable and oversized bodies before the GET operation.
		routing := obj(t, d.root["x-routing-errors"])
		if routing[status] == nil {
			t.Fatalf("missing x-routing-errors/%s", status)
		}
		r, ref := d.resolve(t, obj(t, routing[status]), "#/x-routing-errors/"+status)
		checkResponse(t, d, r, ref, w)
		return
	}
	route := obj(t, obj(t, d.root["paths"])[path])
	responses := obj(t, obj(t, route["get"])["responses"])
	r, ref := d.resolve(t, obj(t, responses[status]), "#/paths/"+pointer(path)+"/get/responses/"+status)
	checkResponse(t, d, r, ref, w)
}

func checkResponse(t *testing.T, d document, r object, ref string, w *httptest.ResponseRecorder) {
	t.Helper()
	header := obj(t, obj(t, r["headers"])["X-Request-ID"])
	_, h := d.resolve(t, header, ref+"/headers/X-Request-ID")
	d.check(t, h+"/schema", w.Header().Get("X-Request-ID"))
	media := w.Header().Get("Content-Type")
	spec := obj(t, obj(t, r["content"])[media])
	if w.Code >= 400 {
		d.checkErrors(t, strconv.Itoa(w.Code), spec, make(map[string]string))
	}
	var body any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	d.check(t, ref+"/content/"+pointer(media)+"/schema", body)
	if !reflect.DeepEqual(body, d.example(t, r, "default")) {
		t.Errorf("response differs from documented example: %s", w.Body)
	}
}
