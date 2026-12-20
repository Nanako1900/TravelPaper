package web

import (
	"errors"
	"io"
	"mime"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExportDispositionKeepsOneSafeUTF8FileName(t *testing.T) {
	for _, tc := range []struct{ title, ext, want string }{
		{"星原 雾川+%'", ".md", "星原 雾川+%'.md"},
		{" ../雾川\\星原\r\n\u202e:?. ", ".zip", "_雾川_星原_____.zip"},
		{" ... ", ".md", "travelpaper.md"},
		{strings.Repeat("𠀀", 80), ".zip", strings.Repeat("𠀀", 62) + ".zip"},
	} {
		header := exportDisposition(tc.title, tc.ext)
		media, params, err := mime.ParseMediaType(header)
		if err != nil || media != "attachment" || len(params) != 1 || params["filename"] != tc.want || !utf8.ValidString(params["filename"]) || len(params["filename"]) > 255 {
			t.Fatalf("unexpected filename %q", params["filename"])
		}
		if !strings.HasPrefix(header, `attachment; filename="travelpaper`+tc.ext+`"; filename*=UTF-8''`) || strings.ContainsAny(header, "\r\n") || strings.Contains(header, "+") {
			t.Fatal("unsafe or ambiguous attachment header")
		}
	}
}

type downloadProbe struct {
	*httptest.ResponseRecorder
	flushes int
	fail    error
	short   bool
}

func (p *downloadProbe) Write(b []byte) (int, error) {
	if p.short {
		return len(b) - 1, nil
	}
	return p.ResponseRecorder.Write(b)
}
func (p *downloadProbe) FlushError() error { p.flushes++; return p.fail }

func TestDownloadFlushesFirstZIPBlockOnceAndStopsOnFailure(t *testing.T) {
	for _, tc := range []struct {
		ext        string
		short      bool
		fail, want error
		flushes    int
	}{
		{".zip", false, nil, nil, 1},
		{".md", false, nil, nil, 0},
		{".zip", true, nil, io.ErrShortWrite, 0},
		{".zip", false, io.ErrClosedPipe, io.ErrClosedPipe, 1},
	} {
		p := &downloadProbe{ResponseRecorder: httptest.NewRecorder(), fail: tc.fail, short: tc.short}
		out := download{w: p, title: "示例之旅", ext: tc.ext}
		for range 3 {
			_, err := out.Write([]byte("雾川"))
			if !errors.Is(err, tc.want) {
				t.Fatalf("write error %v want %v", err, tc.want)
			}
			if err != nil {
				break
			}
		}
		if p.flushes != tc.flushes || !out.started {
			t.Fatalf("flush count %d want %d", p.flushes, tc.flushes)
		}
	}
}
