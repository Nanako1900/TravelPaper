//go:build integration

package contract_test

import (
	"bytes"
	"errors"
	"image"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/gen2brain/h265/heic"
)

// The test image is small enough to decode either way. The mismatch itself
// must stop server decoding, even below the limit for an honest 10-bit file.
func TestB8HEICForgedDepthKeepsOriginalAndAllowsClientPreview(t *testing.T) {
	s := b8Book(t)
	var b bytes.Buffer
	if err := heic.Encode(&b, image.NewGray(image.Rect(0, 0, 128, 96)), heic.EncodeOptions{BitDepth: 10}); err != nil {
		t.Fatal(err)
	}
	valid := b.Bytes()
	honest := s.upload(t, valid, "雾川.heic", nil)
	s.process(t)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", honest, "", 200).body, object{"preview": "ready", "width": 128, "height": 96})

	// Alter only the container declarations. The actual SPS still describes
	// the encoder's 10-bit payload.
	forged := bytes.Clone(valid)
	config, pixi := bytes.Index(forged, []byte("hvcC")), bytes.Index(forged, []byte("pixi"))
	if config < 0 || pixi < 0 || forged[config+21]&7 != 2 || forged[config+22]&7 != 2 {
		t.Fatal("test encoder did not produce a 10-bit HEIC")
	}
	forged[config+21] &= 0xf8
	forged[config+22] &= 0xf8
	for i := range int(forged[pixi+8]) {
		forged[pixi+9+i] = 8
	}
	path := s.upload(t, forged, "星原.heic", nil)
	worked, err := s.files.Album.Process(t.Context())
	if !worked || !errors.Is(err, album.ErrDecodeBudget) {
		t.Fatalf("forged depth must be a permanent budget failure, worked=%v err=%v", worked, err)
	}
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "none", "needs_client_preview": true})
	s.absent(t, path, album.Thumb, album.Preview)
	s.put(t, path, b4CameraJPEG(t), true, 204)
	s.process(t)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "ready", "width": 320, "height": 640})
	if !bytes.Equal(s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes(), forged) {
		t.Fatal("server modified the original")
	}
}
