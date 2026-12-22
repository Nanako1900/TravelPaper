package media

import (
	"bytes"
	"errors"
	"image"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/gen2brain/h265/heic"
)

func TestAlbumHEICRegistrationDoesNotExtendAttachmentFormats(t *testing.T) {
	var b bytes.Buffer
	if err := heic.Encode(&b, image.NewGray(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	if _, kind, err := image.DecodeConfig(bytes.NewReader(b.Bytes())); kind != "heic" || err != nil {
		t.Fatal("expected globally registered HEIC decoder")
	}
	for _, declared := range []string{"image/heic", "image/heif", "image/jpeg", "image/png"} {
		if img, tag, err := decodeImage(b.Bytes(), declared); img != nil || tag != 0 || err == nil {
			t.Fatalf("ordinary attachment accepted HEIC as %s", declared)
		}
	}
}

// The ordinary attachment allowlist rejects these ISO BMFF types before
// decodeImage runs, for both photos and documents. Its ftyp guard must not
// silently remove a previously accepted format.
func TestAlbumOtherFTYPFormatsAlreadyRejectedByAttachments(t *testing.T) {
	for brand, mime := range map[string]string{"mp42": "video/mp4", "qt  ": "video/quicktime", "avif": "image/avif"} {
		b := []byte("\x00\x00\x00\x14ftyp" + brand + "\x00\x00\x00\x00" + brand)
		for _, declared := range []string{"", mime, "image/jpeg"} {
			for _, photo := range []bool{true, false} {
				_, err := Process(t.Context(), b, declared, photo)
				var invalid *core.Error
				if !errors.As(err, &invalid) || invalid.Code != core.InvalidRequest || len(invalid.Fields) != 1 || invalid.Fields[0] != "file" {
					t.Fatalf("%s photo=%v declared=%q should fail the attachment content check: %v", mime, photo, declared, err)
				}
			}
			if img, tag, err := decodeImage(b, declared); img != nil || tag != 0 || err == nil {
				t.Fatalf("attachment decoder accepted %s as %s", mime, declared)
			}
		}
	}
}
