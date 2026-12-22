//go:build integration

package contract_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io/fs"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/gen2brain/h265/heic"
)

func TestHEICUnsupportedMatrixStopsAfterOneAttemptAndAcceptsClientPreview(t *testing.T) {
	s := b8Book(t)
	var b bytes.Buffer
	if err := heic.Encode(&b, image.NewYCbCr(image.Rect(0, 0, 128, 96), image.YCbCrSubsampleRatio420)); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	i := bytes.Index(data, []byte("nclx"))
	if i < 0 || binary.BigEndian.Uint16(data[i+8:]) != 6 {
		t.Fatal("expected encoded 601 color matrix")
	}
	binary.BigEndian.PutUint16(data[i+8:], 14)
	path := s.upload(t, data, "示例之旅.heic", nil)
	worked, err := s.files.Album.Process(t.Context())
	if !worked || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected missing client fallback on first attempt: worked=%v err=%v", worked, err)
	}
	var state string
	var attempts int
	if err = s.pool.QueryRow(t.Context(), "SELECT preview, preview_attempts FROM album_photos WHERE id=$1", b8ID(path)).Scan(&state, &attempts); err != nil {
		t.Fatal(err)
	}
	if state != "none" || attempts != 1 {
		t.Fatalf("matrix failure remained %q after %d attempts", state, attempts)
	}
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "none", "needs_client_preview": true})
	s.absent(t, path, album.Thumb, album.Preview)
	s.put(t, path, b4CameraJPEG(t), true, 204)
	s.process(t)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "ready", "width": 320, "height": 640})
	if !bytes.Equal(s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes(), data) {
		t.Fatal("original changed")
	}
}
