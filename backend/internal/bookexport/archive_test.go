package bookexport_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func brokenZIP(t *testing.T, buf *bytes.Buffer) {
	t.Helper()
	if _, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); !errors.Is(err, zip.ErrFormat) {
		t.Fatalf("partial stream was finalized: %v", err)
	}
}

func step(t *testing.T, err, cause error, want string) {
	t.Helper()
	s, ok := errors.AsType[*diagnostic.StepError](err)
	if !errors.Is(err, cause) || !ok || s.Module != "bookexport" || s.Step != want || err.Error() != want {
		t.Fatalf("expected safe %q diagnostic preserving cause, got %v", want, err)
	}
}

func TestArchiveOpenErrorsDoNotFinishPartialFiles(t *testing.T) {
	f := example()
	f.upload(t, f.Request(), nil, false, "雾川")
	f.upload(t, f.Request(), nil, false, "星原")
	a := f.prepare(t, f.Request())
	private := core.NewID()
	cause := errors.New(private)
	for _, failAt := range []int{1, 2} {
		var buf, logs bytes.Buffer
		calls := 0
		err := a.Write(t.Context(), &buf, func(ctx context.Context, r core.Record) (object.File, error) {
			calls++
			if calls == failAt {
				return object.File{}, cause
			}
			return f.open(ctx, r)
		})
		step(t, err, cause, "open attachment")
		diagnostic.Failure(diagnostic.New(&logs, slog.LevelInfo, "", ""), "export", err)
		if strings.Contains(logs.String(), private) || calls != failAt {
			t.Fatal("exposed storage error or continued after failure")
		}
		if failAt == 1 && buf.Len() != 0 {
			t.Fatal("first open failure committed the response")
		}
		if failAt == 2 && !bytes.Contains(buf.Bytes(), []byte("雾川")) {
			t.Fatal("next open preceded first write")
		}
		brokenZIP(t, &buf)
	}
}

func TestArchiveRejectsShortReadBeforeAnyOutput(t *testing.T) {
	f := example()
	f.upload(t, f.Request(), nil, false, "示例之旅")
	a := f.prepare(t, f.Request())
	var buf bytes.Buffer
	err := a.Write(t.Context(), &buf, func(ctx context.Context, r core.Record) (object.File, error) {
		file, openErr := f.open(ctx, r)
		file.Content = file.Content[:len(file.Content)-1]
		return file, openErr
	})
	step(t, err, fs.ErrInvalid, "check attachment size")
	if buf.Len() != 0 {
		t.Fatal("truncated first file committed a response")
	}
	err = a.Write(t.Context(), &buf, nil)
	step(t, err, fs.ErrInvalid, "open attachment")
}

type destination func([]byte) (int, error)

func (d destination) Write(p []byte) (int, error) { return d(p) }

func TestArchiveStopsOnWriteFailureBeforeOpeningNext(t *testing.T) {
	f := example()
	f.upload(t, f.Request(), nil, false, "星原")
	f.upload(t, f.Request(), nil, false, "雾川")
	a := f.prepare(t, f.Request())
	for _, failure := range []error{io.ErrClosedPipe, nil} {
		calls := 0
		w := destination(func(p []byte) (int, error) { return len(p) - 1, failure })
		err := a.Write(t.Context(), w, func(ctx context.Context, row core.Record) (object.File, error) {
			calls++
			return f.open(ctx, row)
		})
		want := failure
		if want == nil {
			want = io.ErrShortWrite
		}
		step(t, err, want, "write attachment")
		if calls != 1 {
			t.Fatalf("opened %d objects for one failed write", calls)
		}
	}
}

func TestArchivePropagatesManifestAndCloseErrors(t *testing.T) {
	f := example()
	a := f.prepare(t, f.Request())
	for _, tc := range []struct{ marker, step string }{
		{"book.json", "write book"}, {"history.json", "write history"}, {"PK\x05\x06", "finish archive"},
	} {
		var b bytes.Buffer
		w := destination(func(p []byte) (int, error) {
			if bytes.Contains(p, []byte(tc.marker)) {
				return 0, io.ErrClosedPipe
			}
			return b.Write(p)
		})
		step(t, a.Write(t.Context(), w, nil), io.ErrClosedPipe, tc.step)
		brokenZIP(t, &b)
	}
}

func TestArchiveCancellationBeforeOpenAfterOpenAndWhileWriting(t *testing.T) {
	f := example()
	f.upload(t, f.Request(), nil, false, strings.Repeat("星原", 30000))
	f.upload(t, f.Request(), nil, false, "雾川")
	a := f.prepare(t, f.Request())
	for _, tc := range []struct {
		when          string
		opens, writes int
	}{
		{"before", 0, 0}, {"after", 1, 0}, {"during", 1, 1},
	} {
		t.Run(tc.when, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.when == "before" {
				cancel()
			}
			var b bytes.Buffer
			opens, writes := 0, 0
			w := destination(func(p []byte) (int, error) {
				writes++
				if len(p) > 32<<10 {
					t.Fatal("unbounded write")
				}
				if tc.when == "during" {
					cancel()
				}
				return b.Write(p)
			})
			err := a.Write(ctx, w, func(c context.Context, r core.Record) (object.File, error) {
				opens++
				if c != ctx {
					t.Fatal("lost request context")
				}
				if tc.when == "after" {
					cancel()
				}
				return f.open(c, r)
			})
			if !errors.Is(err, context.Canceled) || opens != tc.opens || writes != tc.writes {
				t.Fatalf("opens %d writes %d error %v", opens, writes, err)
			}
			brokenZIP(t, &b)
		})
	}
}

func TestArchiveFileNamesStayUnderAttachments(t *testing.T) {
	tests := []struct{ input, want string }{
		{"../雾川\\星原\r\n\x00\u202e:?.jpg", ".._雾川_星原______.jpg"},
		{"..", "_"},
		{"示例之旅.jpg", "示例之旅.jpg"},
		{strings.Repeat("星原", 96) + ".jpg", strings.Repeat("星原", 35) + "星.jpg"},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			f := example()
			key := f.upload(t, f.Request(), nil, false, "示例之旅")
			// Uploads reject separators. Simulate a legacy imported filename.
			r := f.Image.Records[core.Key{Kind: "attachment", ID: key}]
			r.Data["filename"] = tc.input
			name := "attachments/" + key + "-" + tc.want
			files := f.export(t, f.Request())
			if len(files) != 3 || !utf8.ValidString(name) || !bytes.Equal(files[name], f.objects[r.Data.String("_object")]) {
				t.Fatalf("missing safe entry %q", name)
			}
		})
	}
}

func TestArchiveHoldsOnlyPreparedRevision(t *testing.T) {
	f := example()
	key := f.upload(t, f.Request(), nil, false, "雾川")
	a := f.prepare(t, f.Request())
	f.run(t, f.Request(), changes.Command{Name: "deleteAttachment", Target: key, Version: number(1)})
	var b bytes.Buffer
	if err := a.Write(t.Context(), &b, f.open); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil || len(zr.File) != 3 || zr.File[0].Name != "attachments/"+key+"-雾川.jpg" {
		t.Fatalf("prepared revision changed: %v", err)
	}
	checkFiles(t, f, f.export(t, f.Request()))
}

func TestArchiveRejectsUnsafeFileIdentifier(t *testing.T) {
	f := example()
	key := f.upload(t, f.Request(), nil, false, "星原")
	checkFiles(t, f, f.export(t, f.Request()), key)
	old := core.Key{Kind: "attachment", ID: key}
	r := f.Image.Records[old]
	delete(f.Image.Records, old)
	r.ID = "../星原"
	f.Image.Records[r.Key] = r
	checkFiles(t, f, f.export(t, f.Request()))
}
