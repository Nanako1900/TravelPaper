package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func requireInvalid(t *testing.T, data []byte, declared string, photo bool, field string) {
	t.Helper()
	file, err := Process(t.Context(), data, declared, photo)
	var domain *core.Error
	if !errors.As(err, &domain) || domain.Code != core.InvalidRequest ||
		!reflect.DeepEqual(domain.Fields, []string{field}) || !reflect.DeepEqual(file, object.File{}) {
		t.Fatalf("expected empty result and invalid %s, got MIME %q and error %v", field, file.MIME, err)
	}
}

func jpegImage(t *testing.T, data []byte, width, height int) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if want := image.Rect(0, 0, width, height); img.Bounds() != want {
		t.Fatalf("JPEG dimensions %v, want %v", img.Bounds(), want)
	}
	return img
}

func pngData(t *testing.T, src image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageDeclarations(t *testing.T) {
	data := pngData(t, image.NewGray(image.Rect(0, 0, 8, 4)))
	for _, declaration := range []string{"", "image/png", "IMAGE/PNG; name=\"file.png\"", "application/octet-stream"} {
		f, err := Process(t.Context(), data, declaration, false)
		if err != nil || f.MIME != "image/png" {
			t.Fatalf("declaration %q returned %q, %v", declaration, f.MIME, err)
		}
	}
	for _, declaration := range []string{"image/jpeg", "text/html", "image/png; bad", "application/octet-stream; bad"} {
		requireInvalid(t, data, declaration, false, "mime")
	}
}

func TestNonImageAndTruncatedImageRejected(t *testing.T) {
	data := pngData(t, image.NewGray(image.Rect(0, 0, 8, 4)))
	if _, err := Process(t.Context(), data, "image/png", true); err != nil {
		t.Fatal(err)
	}
	for name, input := range map[string][]byte{
		"empty":    nil,
		"html":     []byte("<!doctype html><title>示例之旅</title>"),
		"script":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"header":   data[:8],
		"bad IDAT": bytes.Replace(data, []byte("IDAT"), []byte("JUNK"), 1),
		"short":    data[:len(data)-1],
	} {
		t.Run(name, func(t *testing.T) {
			requireInvalid(t, input, "image/png", true, "file")
		})
	}
}

func TestImageSizeBoundaries(t *testing.T) {
	for _, valid := range []image.Point{{X: 1, Y: 1}, {X: 16384, Y: 2}, {X: 2, Y: 16384}, {X: 8000, Y: 4000}} {
		if !validSize(valid.X, valid.Y) {
			t.Errorf("valid image dimensions rejected %v", valid)
		}
	}
	for _, invalid := range []image.Point{{X: 0, Y: 1}, {X: 1, Y: 0}, {X: 16385, Y: 2}, {X: 2, Y: 16385}, {X: 8001, Y: 4000}} {
		if validSize(invalid.X, invalid.Y) {
			t.Errorf("invalid image dimensions accepted %v", invalid)
		}
	}
	for _, bounds := range []image.Rectangle{image.Rect(0, 0, 16385, 2), image.Rect(0, 0, 2, 16385)} {
		requireInvalid(t, pngData(t, image.NewGray(bounds)), "image/png", false, "file")
	}
}

func TestFileByteLimit(t *testing.T) {
	// Bytes after IEND are discarded, but they still count against upload size.
	src := make([]byte, (20<<20)+1)
	copy(src, pngData(t, image.NewGray(image.Rect(0, 0, 2, 1))))
	f, err := Process(t.Context(), src[:20<<20], "image/png", false)
	if err != nil || len(f.Content) >= len(src)-1 {
		t.Fatalf("valid file at limit was rejected or retained trailing data, error %v", err)
	}
	if _, err = Process(t.Context(), src, "image/png", false); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over limit got %v, want ErrTooLarge", err)
	}
}

func TestEncodedByteLimit(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 32, 16))
	for _, quality := range []int{0, 92} {
		data, err := encode(t.Context(), img, quality, object.MaxFileBytes)
		if err != nil {
			t.Fatal(err)
		}
		atLimit, err := encode(t.Context(), img, quality, len(data))
		if err != nil || !bytes.Equal(atLimit, data) {
			t.Fatalf("exact size encode failed, error %v", err)
		}
		tooLarge, err := encode(t.Context(), img, quality, len(data)-1)
		if !errors.Is(err, ErrTooLarge) || tooLarge != nil {
			t.Fatalf("expected ErrTooLarge with no partial result, got %v", err)
		}
	}
}

func TestCumulativePreviewLimit(t *testing.T) {
	page := image.NewGray(image.Rect(0, 0, 16, 16))
	first := object.File{}
	if err := addPreview(t.Context(), &first, page); err != nil {
		t.Fatal(err)
	}
	n := len(first.Pages[0])
	prev := make([]byte, (8<<20)-n+1)
	copy(prev, first.Pages[0])
	atLimit := object.File{Pages: [][]byte{prev[:len(prev)-1]}}
	if err := addPreview(t.Context(), &atLimit, page); err != nil || len(atLimit.Pages) != 2 {
		t.Fatalf("rejected preview at limit, error %v", err)
	}
	over := object.File{Pages: [][]byte{prev}}
	var domain *core.Error
	err := addPreview(t.Context(), &over, page)
	if !errors.As(err, &domain) || !reflect.DeepEqual(domain, core.Invalid("file")) || len(over.Pages) != 1 {
		t.Fatalf("expected preview budget error, got %v", err)
	}
}

func TestBusyDecoderHonorsCancellation(t *testing.T) {
	for _, tc := range []struct {
		slot chan struct{}
		data []byte
	}{
		{imageSlot, pngData(t, image.NewGray(image.Rect(0, 0, 2, 1)))},
		{pdfSlot, samplePDF(1)},
	} {
		if cap(tc.slot) != 1 || len(tc.slot) != 0 {
			t.Fatal("expected one available decoder")
		}
		tc.slot <- struct{}{}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		_, err := Process(ctx, tc.data, "", false)
		cancel()
		<-tc.slot
		var step *diagnostic.StepError
		if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &step) ||
			step.Module != "media" || step.Step != "wait for decoder" {
			t.Fatalf("expected media wait deadline, got %v", err)
		}
	}
}

func TestReencodedJPEGTooLarge(t *testing.T) {
	// A compact JPEG with detailed texture can expand at the higher
	// quality used for vouchers. Construct it without a large binary fixture.
	src := image.NewGray(image.Rect(0, 0, 6400, 4000))
	state := uint32(1)
	for i := range 65536 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		src.Pix[i] = byte(state >> 24)
	}
	for n := 65536; n < len(src.Pix); n *= 2 {
		copy(src.Pix[n:], src.Pix[:n])
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 60}); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > object.MaxFileBytes {
		t.Fatal("source must be under the limit")
	}
	f, err := Process(t.Context(), buf.Bytes(), "image/jpeg", false)
	if !errors.Is(err, ErrTooLarge) || len(f.Content) != 0 {
		t.Fatalf("expected ErrTooLarge, got %d bytes and error %v", len(f.Content), err)
	}
}
