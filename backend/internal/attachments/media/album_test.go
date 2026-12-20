package media

import (
	"bytes"
	"image"
	"testing"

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
		if img, tag := decodeImage(b.Bytes(), declared); img != nil || tag != 0 {
			t.Fatalf("ordinary attachment accepted HEIC as %s", declared)
		}
	}
}
