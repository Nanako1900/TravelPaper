package album

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type sparseFiles struct {
	Files
	opened, closed int
	n              int64
	largest        int
}

func (s *sparseFiles) OpenAlbum(_ context.Context, k Key, off, n int64) (io.ReadCloser, error) {
	if k.Part != Original || off != 0 || n != -1 {
		return nil, fs.ErrInvalid
	}
	s.opened++
	return s, nil
}

func (s *sparseFiles) Read(p []byte) (int, error) {
	s.n += int64(len(p))
	s.largest = max(s.largest, len(p))
	clear(p)
	return len(p), nil
}
func (s *sparseFiles) Close() error { s.closed++; return nil }

// Retain only the final 4 KiB of a sparse ZIP so archive/zip can read the
// central directory and verify the ZIP64 size without storing the payload.
type sparseZIP struct {
	n    int64
	tail [4096]byte
}

func (z *sparseZIP) Write(p []byte) (int, error) {
	n := len(p)
	z.n += int64(n)
	if n >= len(z.tail) {
		copy(z.tail[:], p[n-len(z.tail):])
	} else {
		copy(z.tail[:], z.tail[n:])
		copy(z.tail[len(z.tail)-n:], p)
	}
	return n, nil
}
func (z *sparseZIP) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off+int64(len(p)) > z.n {
		return 0, io.EOF
	}
	clear(p)
	start := z.n - int64(len(z.tail))
	if off+int64(len(p)) > start {
		copy(p[max(start-off, 0):], z.tail[max(off-start, 0):])
	}
	return len(p), nil
}

func TestAlbumZIP64OneEntryLargerThanFourGiB(t *testing.T) {
	const size = 1<<32 + 37
	files := new(sparseFiles)
	out := new(sparseZIP)
	p := Photo{Filename: "星原.dng", Name: "阿树", Size: size}
	if err := New(nil, files).Zip(t.Context(), out, []Photo{p}, "2099-01-01"); err != nil {
		t.Fatal(err)
	}
	if files.n != size || files.largest > 64<<10 || files.closed != 1 || !bytes.Contains(out.tail[:], []byte("PK\x06\x06")) {
		t.Fatal("missing ZIP64 directory or unbounded read")
	}
	z, err := zip.NewReader(out, out.n)
	if err != nil || len(z.File) != 1 || z.File[0].Method != zip.Store || z.File[0].UncompressedSize64 != size || z.File[0].CompressedSize64 != size {
		t.Fatal("incorrect ZIP64 stored size")
	}
}

type stopZIP struct {
	cancel  context.CancelFunc
	written int
}

func (w *stopZIP) Write(p []byte) (int, error) {
	w.written += len(p)
	if w.written > 4096 {
		w.cancel()
	}
	return len(p), nil
}

func TestAlbumZIPStopsReadingWhenBrowserDisconnects(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	files := new(sparseFiles)
	p := Photo{Filename: "星原.dng", Name: "阿树", Size: 1 << 32}
	err := New(nil, files).Zip(ctx, &stopZIP{cancel: cancel}, []Photo{p, p}, "2099-01-01")
	if !errors.Is(err, context.Canceled) || files.opened != 1 || files.closed != 1 || files.n > 64<<10 {
		t.Fatalf("cancellation error %v, opens %d, closes %d, read %d", err, files.opened, files.closed, files.n)
	}
}

func TestAlbumZIPPathsStaySafeAndUnique(t *testing.T) {
	day := "2099-01-02"
	first, _ := time.Parse(time.DateOnly, "2099-01-01")
	seen := map[string]bool{}
	names := map[string]int{}
	for _, name := range []string{"../星原/..", "CON.txt", "LPT9", "\r\n/\\\u202e.\x00", "..", "e\u0301.jpeg", "É.jpeg", "é (2).jpeg", "é.jpeg", strings.Repeat("雾", 100) + ".png", strings.Repeat("雾", 100) + ".png"} {
		p := Photo{Date: &day, Item: &day, Title: "../星原\\\u2066", Name: " .\t小禾.. ", Filename: name}
		got := archivePath(p, first, names)
		if path.IsAbs(got) || path.Clean(got) != got || strings.Contains(got, "..") || seen[strings.ToLower(got)] || strings.Count(got, "/") != 3 || !utf8.ValidString(got) {
			t.Fatalf("unsafe path %q", got)
		}
		seen[strings.ToLower(got)] = true
		for _, part := range strings.Split(got, "/") {
			if len(part) > 225 || strings.Trim(part, " .") != part || strings.ContainsAny(part, "\\:*?\"<>|") || strings.IndexFunc(part, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
				t.Fatalf("unsafe path component %q", part)
			}
		}
		if strings.HasSuffix(name, ".png") && !strings.HasSuffix(got, ".png") {
			t.Fatal("lost extension")
		}
	}
	if safeName("CON.txt") != "_CON.txt" || safeName("LPT9") != "_LPT9" || safeName("..") != "_" {
		t.Fatal("reserved name")
	}
}

// Force saturation and simulate an account with an open ZIP on another node.
type accountBusy struct{ Repository }

func (accountBusy) AlbumLock(context.Context, string, func(context.Context) error) error {
	return &core.Error{Code: DownloadInProgress}
}
func TestDownloadReportsExistingAccountStreamBeforeGlobalLimit(t *testing.T) {
	s := New(accountBusy{}, nil)
	for range cap(s.downloads) {
		s.downloads <- struct{}{}
	}
	err := s.Download(t.Context(), Scope{}, Filter{}, nil)
	if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != DownloadInProgress {
		t.Fatalf("account lock lost to global limit: %v", err)
	}
}
