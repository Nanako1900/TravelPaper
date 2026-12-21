//go:build integration

package contract_test

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"io"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
)

type b8BlockedOriginal struct {
	album.Files
	id               string
	entered, release chan struct{}
	once             sync.Once
}

func (f *b8BlockedOriginal) OpenAlbum(ctx context.Context, k album.Key, off, n int64) (io.ReadCloser, error) {
	if k.ID == f.id && k.Part == album.Original {
		f.once.Do(func() { close(f.entered) })
		select {
		case <-f.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.Files.OpenAlbum(ctx, k, off, n)
}

func TestB8CompleteDoesNotWaitForBusyWorker(t *testing.T) {
	b8CompleteWithBusyWorker(t, false)
}

func TestB8ClientPreviewAndCompleteDoNotWaitForBusyWorker(t *testing.T) {
	b8CompleteWithBusyWorker(t, true)
}

func b8CompleteWithBusyWorker(t *testing.T, withPreview bool) {
	t.Helper()
	s := b8Book(t)
	slow := s.upload(t, b4PNG(t).file, "雾川.png", nil)
	data := b4CameraJPEG(t)
	path := s.register(t, data, "星原.jpg", nil)
	s.put(t, path, data, false, 204)

	service := s.files.Album
	block := &b8BlockedOriginal{Files: service.Files, id: b8ID(slow), entered: make(chan struct{}), release: make(chan struct{})}
	service.Files = block
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var work sync.WaitGroup
	var worked bool
	var err error
	work.Go(func() { worked, err = service.Process(ctx) })
	defer func() {
		close(block.release)
		work.Wait()
		service.Files = block.Files
		if !worked || err != nil {
			t.Errorf("preview worker did not finish: %v", err)
		}
	}()
	select {
	case <-block.entered:
	case <-ctx.Done():
		t.Fatal("worker never acquired the decoder")
	}
	// Do not release the worker until the independent completion returns.
	deadline, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if withPreview {
		preview := s.request(t, s.who, "uploadAlbumPreview", path, "", "Content-Type", "image/jpeg").WithContext(deadline)
		preview.Body = io.NopCloser(bytes.NewReader(data))
		preview.ContentLength = int64(len(data))
		response := httptest.NewRecorder()
		s.handler.ServeHTTP(response, preview)
		if deadline.Err() != nil {
			t.Fatal("client JPEG queued behind a different photo")
		}
		s.check(t, "uploadAlbumPreview", response, 204)
	}
	req := s.request(t, s.who, "completeAlbumPhoto", path, "").WithContext(deadline)
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, req)
	if deadline.Err() != nil {
		t.Fatal("completion queued behind a different photo")
	}
	wantFields(t, s.check(t, "completeAlbumPhoto", w, 200).body, object{"id": b8ID(path), "state": "ready", "version": 2})
}

func TestB8UntrustedDimensionsAndEarlyPreview(t *testing.T) {
	s := b8Book(t)
	raw := []byte("雾川")
	for _, wh := range [][2]int{{1, 2147483647}, {16385, 1024}, {1024, 16385}, {1, 21}, {21, 1}} {
		in := b8Input(raw, "雾川.raw", object{"width": wh[0], "height": wh[1]})
		s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, in), 400)
	}
	// A plausible but deliberately false aspect must be corrected whether
	// we publish the sanitized client image or render from the original.
	for _, tc := range []struct {
		file string
		data []byte
		w, h int
	}{
		{"雾川.raw", raw, 320, 640},
		{"星原.png", b4PNG(t).file, 8, 4},
		// An 8064 x 6048 baseline SOF is enough to exercise the over-budget fallback.
		{"星原.jpg", []byte{0xff, 0xd8, 0xff, 0xc0, 0, 17, 8, 0x17, 0xa0, 0x1f, 0x80, 3, 1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0, 0xff, 0xda, 0, 12}, 320, 640},
	} {
		path := s.register(t, tc.data, tc.file, object{"width": 20, "height": 1})
		s.put(t, path, tc.data, false, 204)
		var thin bytes.Buffer
		if err := jpeg.Encode(&thin, image.NewGray(image.Rect(0, 0, 1, 21)), nil); err != nil {
			t.Fatal(err)
		}
		s.put(t, path, thin.Bytes(), true, 400)
		s.put(t, path, b4CameraJPEG(t), true, 204)
		s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
		s.process(t)
		wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "ready", "width": tc.w, "height": tc.h, "version": 2})
		cfg, err := jpeg.DecodeConfig(s.get(t, "getAlbumPreview", path, 200).Body)
		if err != nil || cfg.Width != tc.w || cfg.Height != tc.h {
			t.Fatalf("%s dimensions do not match the published image", tc.file)
		}
	}
}

func TestB8RegistrationEstimatesAndRAWExtensions(t *testing.T) {
	s := b8Book(t)
	for _, tc := range []struct {
		name, declared string
		w, h           int
		hint           bool
	}{
		{"雾川.jpg", "image/jpeg", 6000, 4000, false},
		{"雾川.HEIC", "image/heic", 5712, 4284, false},
		{"星原.jpg", "image/jpeg", 8064, 6048, true},
		{"星原.heif", "image/heif", 8064, 6048, true},
		{"星原", "image/jpeg", 8064, 6048, true},
		{"星原.tif", "image/tiff", 3000, 2000, true},
		{"雾川.png", "image/png", 16384, 820, false},
	} {
		in := b8Input([]byte(tc.name), tc.name, object{"width": tc.w, "height": tc.h, "declared_mime": tc.declared})
		r := s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, in), 201)
		wantFields(t, r.body, object{"needs_client_preview": tc.hint})
	}
	for _, ext := range []string{"crw", "3FR", "iiq", "erf", "mrw", "x3f", "sr2", "KDC"} {
		name := "星原." + ext
		data := []byte(name)
		path := s.register(t, data, name, nil)
		wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"needs_client_preview": true})
		s.put(t, path, data, false, 204)
		r := s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
		wantFields(t, r.body, object{"mime": "application/octet-stream"})
		if !bytes.Equal(data, s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes()) {
			t.Fatalf("changed %s bytes", ext)
		}
	}
}
