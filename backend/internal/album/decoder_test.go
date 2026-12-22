package album

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"io/fs"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/media"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/gen2brain/h265/heic"
)

func TestAlbumAndAttachmentsShareOriginalDecoder(t *testing.T) {
	s := New(nil, nil)
	jpg, err := encode(image.NewGray(image.Rect(0, 0, 8, 5)), 2048, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("busy", func(t *testing.T) {
		if err := s.enterDecoder(t.Context()); err != nil {
			t.Fatal(err)
		}
		defer s.leaveDecoder()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := s.sanitizedClientJPEG(ctx, jpg); err != nil {
			t.Fatalf("client preview blocked by original: %v", err)
		}
		wait, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer stop()
		_, err := media.Process(wait, jpg, "image/jpeg", false)
		var step *diagnostic.StepError
		if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &step) || step.Step != "wait for decoder" {
			t.Errorf("attachment did not wait for album worker: %v", err)
		}
		other := New(nil, nil)
		if other.decoder != s.decoder {
			t.Error("album services received distinct process slots")
		}
	})
	if _, err := media.Process(t.Context(), jpg, "image/jpeg", true); err != nil {
		t.Fatalf("attachment after worker released the slot: %v", err)
	}
}

type matrixFiles struct {
	Files
	original, client, thumb []byte
	previewErr              error
}

func (m *matrixFiles) OpenAlbum(_ context.Context, k Key, off, n int64) (io.ReadCloser, error) {
	if k.Part == Preview {
		if m.previewErr != nil {
			return nil, m.previewErr
		}
		return io.NopCloser(bytes.NewReader(m.client)), nil
	}
	return io.NopCloser(io.NewSectionReader(bytes.NewReader(m.original), off, n)), nil
}

func (m *matrixFiles) PutAlbum(_ context.Context, k Key, r io.Reader, _ int64) error {
	if k.Part != Thumb {
		return fs.ErrInvalid
	}
	var err error
	m.thumb, err = io.ReadAll(r)
	return err
}

func TestUnsupportedHEICMatrixPreservesCauseAndClientFallback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		depth  int
		matrix byte
	}{
		{"native planes", 8, 8},
		{"deep codec", 10, 14},
		{"deep limited range YCgCo", 12, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkMatrixFallback(t, tc.depth, tc.matrix)
		})
	}
}

func checkMatrixFallback(t *testing.T, depth int, matrix byte) {
	t.Helper()
	original, _, _ := generatedHEVC(t, depth)
	if _, err := heifImage(bytes.NewReader(original), 64*64); err != nil {
		t.Fatal(err)
	}
	idx := bytes.Index(original, []byte("nclx"))
	if idx < 0 || idx+11 > len(original) || original[idx+9] != 6 {
		t.Fatal("expected BT.601 color description")
	}
	original[idx+9] = matrix
	if depth > 8 && matrix == 8 {
		if _, err := heifImage(bytes.NewReader(original), 64*64); err != nil {
			t.Fatalf("full-range YCgCo should be supported by the deep codec: %v", err)
		}
		original[idx+10] &^= 0x80
	}
	if _, err := heifImage(bytes.NewReader(original), 64*64); !errors.Is(err, heic.ErrUnsupported) {
		t.Fatalf("expected unsupported matrix, got %v", err)
	}
	p := Photo{MIME: "image/heic", Size: int64(len(original))}
	files := &matrixFiles{original: original, previewErr: fs.ErrNotExist}
	s := New(nil, files)
	_, _, state, err := s.render(t.Context(), p)
	if state != "none" || !errors.Is(err, heic.ErrUnsupported) || !errors.Is(err, fs.ErrNotExist) || !PermanentPreviewError(err) {
		t.Errorf("lost unsupported matrix when no JPEG exists: %s, %v", state, err)
	}

	files.previewErr = io.ErrUnexpectedEOF
	_, _, state, err = s.render(t.Context(), p)
	if state != "none" || !errors.Is(err, io.ErrUnexpectedEOF) || PermanentPreviewError(err) {
		t.Errorf("transient JPEG read must stay retryable: %s, %v", state, err)
	}
	files.previewErr = nil
	files.client, err = encode(image.NewGray(image.Rect(0, 0, 40, 25)), 2048, 1)
	if err != nil {
		t.Fatal(err)
	}
	w, h, state, err := s.render(t.Context(), p)
	if err != nil || state != "ready" || w != 40 || h != 25 {
		t.Fatalf("client JPEG fallback returned %dx%d, %s, %v", w, h, state, err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(files.thumb))
	if err != nil || cfg.Width != 40 || cfg.Height != 25 {
		t.Fatalf("missing fallback thumb: %v, %v", cfg, err)
	}
}

func TestHEICMatrixFailureClassification(t *testing.T) {
	plane := image.NewYCbCr(image.Rect(0, 0, 4, 4), image.YCbCrSubsampleRatio444)
	for _, matrix := range []uint16{0, 8} {
		_, err := displayPlanes(plane, heic.ColorInfo{Matrix: matrix})
		if !errors.Is(err, ErrUnsupportedMatrix) || !PermanentPreviewError(err) {
			t.Errorf("expected permanent error for 4:4:4 matrix %d: %v", matrix, err)
		}
	}
	if !PermanentPreviewError(ErrDecodeBudget) || PermanentPreviewError(heic.ErrUnsupported) || PermanentPreviewError(io.ErrUnexpectedEOF) {
		t.Fatal("changed retry policy for decoder or storage errors unrelated to color matrices")
	}
}
