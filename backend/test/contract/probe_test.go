package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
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

func checkProbe(t *testing.T, d document, path string, w *httptest.ResponseRecorder) {
	t.Helper()
	status := strconv.Itoa(w.Code)
	route := obj(t, obj(t, d.root["paths"])[path])
	responses := obj(t, obj(t, route["get"])["responses"])
	r, ref := d.resolve(t, obj(t, responses[status]), "#/paths/"+pointer(path)+"/get/responses/"+status)
	header := obj(t, obj(t, r["headers"])["X-Request-ID"])
	_, h := d.resolve(t, header, ref+"/headers/X-Request-ID")
	d.check(t, h+"/schema", w.Header().Get("X-Request-ID"))
	media := w.Header().Get("Content-Type")
	spec := obj(t, obj(t, r["content"])[media])
	var body any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	d.check(t, ref+"/content/"+pointer(media)+"/schema", body)
	if !reflect.DeepEqual(body, spec["example"]) {
		t.Errorf("response differs from documented example: %s", w.Body)
	}
}
