package fetch

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestDeclaredType(t *testing.T) {
	for _, media := range []string{"", "image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf", "application/octet-stream"} {
		h := http.Header{"Content-Encoding": {"identity"}}
		if media != "" {
			h.Set("Content-Type", media)
		}
		got, ok := contentType(h)
		if !ok || got != media {
			t.Errorf("expected declared type %q", media)
		}
	}
}

func TestInvalidResponse(t *testing.T) {
	for name, tc := range map[string]struct {
		types, encodings []string
		body             string
		length           int64
	}{
		"unsupported":   {[]string{"text/html"}, nil, "example", 7},
		"svg":           {[]string{"image/svg+xml"}, nil, "example", 7},
		"bad parameter": {[]string{"image/png; bad"}, nil, "example", 7},
		"ambiguous":     {[]string{"image/png", "image/jpeg"}, nil, "example", 7},
		"compressed":    {[]string{"image/png"}, []string{"gzip"}, "example", 7},
		"two encodings": {[]string{"image/png"}, []string{"identity", "gzip"}, "example", 7},
		"empty":         {[]string{"image/png"}, nil, "", 0},
		"incomplete":    {[]string{"image/png"}, nil, "example", 8},
	} {
		t.Run(name, func(t *testing.T) {
			resp := &http.Response{
				StatusCode:    http.StatusOK,
				Header:        http.Header{"Content-Type": tc.types, "Content-Encoding": tc.encodings},
				ContentLength: tc.length,
				Body:          io.NopCloser(strings.NewReader(tc.body)),
			}
			data, media, err := readResponse(t.Context(), resp)
			if data != nil || media != "" || !reflect.DeepEqual(err, core.Invalid("source_url")) {
				t.Fatalf("expected only invalid source_url, got %d bytes and %T", len(data), err)
			}
		})
	}
}

func TestReadErrorDiscardsPartialContent(t *testing.T) {
	body := io.MultiReader(strings.NewReader("example"), iotest.ErrReader(errors.New("example read error")))
	resp := &http.Response{
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": {"image/png"}},
		ContentLength: -1,
		Body:          io.NopCloser(body),
	}
	data, media, err := readResponse(t.Context(), resp)
	if data != nil || media != "" || !reflect.DeepEqual(err, core.Invalid("source_url")) {
		t.Fatalf("expected only invalid source_url, got %d bytes and %T", len(data), err)
	}
}

func TestReadLimits(t *testing.T) {
	const maxSize = object.MaxFileBytes
	payload := make([]byte, maxSize+2)
	payload[maxSize-1] = 1
	for name, tc := range map[string]struct {
		declared, size, consumed int
		tooLarge                 bool
	}{
		"declared oversize": {maxSize + 1, maxSize + 1, 0, true},
		"exact":             {maxSize, maxSize, maxSize, false},
		"streamed oversize": {-1, maxSize + 2, maxSize + 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			body := bytes.NewReader(payload[:tc.size])
			resp := &http.Response{
				StatusCode:    http.StatusOK,
				Header:        http.Header{"Content-Type": {"application/pdf"}},
				ContentLength: int64(tc.declared),
				Body:          io.NopCloser(body),
			}
			data, media, err := readResponse(t.Context(), resp)
			if tc.size-body.Len() != tc.consumed {
				t.Errorf("read %d bytes, want %d", tc.size-body.Len(), tc.consumed)
			}
			if tc.tooLarge {
				if data != nil || media != "" || !errors.Is(err, ErrTooLarge) {
					t.Fatalf("expected only ErrTooLarge, got %d bytes and %T", len(data), err)
				}
			} else if err != nil || !bytes.Equal(data, payload[:tc.size]) || media != "application/pdf" {
				t.Fatal("exact size not returned intact")
			}
		})
	}
}
