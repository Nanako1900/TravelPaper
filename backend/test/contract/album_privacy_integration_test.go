//go:build integration

package contract_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"io/fs"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/gen2brain/h265/heic"
)

// Reuse the generated two-tone JPEG with a synthetic GPS IFD at (0, 0).
func TestB8GPSOnlyInOriginalAndOrientationAppliedToBothPreviews(t *testing.T) {
	s := b8Book(t)
	data := b4CameraJPEG(t)
	path := s.upload(t, data, "星原.jpg", nil)
	s.process(t)
	for _, tc := range []struct {
		op   string
		w, h int
	}{{"getAlbumThumb", 200, 400}, {"getAlbumPreview", 320, 640}} {
		preview := s.get(t, tc.op, path, 200).Body.Bytes()
		if bytes.Contains(preview, []byte("Exif\x00\x00")) || bytes.Contains(preview, []byte{255, 225}) || bytes.Contains(preview, []byte{0x25, 0x88, 4, 0}) {
			t.Fatal("preview retained EXIF or GPS")
		}
		img, err := jpeg.Decode(bytes.NewReader(preview))
		if err != nil || img.Bounds() != image.Rect(0, 0, tc.w, tc.h) {
			t.Fatal("wrong oriented preview size")
		}
		top, _, _, _ := img.At(tc.w/2, tc.h/4).RGBA()
		bottom, _, _, _ := img.At(tc.w/2, tc.h*3/4).RGBA()
		if top > 0x1000 || bottom < 0xf000 {
			t.Fatal("wrong rotation")
		}
	}
	for _, op := range []string{"getAlbum", "listAlbumPhotos", "listAlbumActivity", "getAlbumPhoto"} {
		ids := s.book
		if op == "getAlbumPhoto" {
			ids = path
		}
		result := s.call(t, s.who, op, ids, "", 200).body
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal("invalid JSON")
		}
		for _, field := range []string{"gps", "exif", "latitude", "longitude", "coordinates", "location", "uploaded_by_user_id"} {
			if strings.Contains(strings.ToLower(string(raw)), field) {
				t.Fatal("sensitive field in album JSON")
			}
		}
	}
	original := s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes()
	if !bytes.Contains(original, []byte{0x25, 0x88, 4, 0}) || !bytes.Equal(original, data) {
		t.Fatal("lost original GPS directory")
	}
}

func TestB8SanitizesClientPreviewAndPrefersServer(t *testing.T) {
	s := b8Book(t)
	raw := []byte{1, 2, 3}
	in := b8Input(raw, "星原.raw", nil)
	photo := s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, in), 201).body
	wantFields(t, photo, object{"needs_client_preview": true})
	path := s.book + "/" + textField(t, photo, "id")
	const script = "<script>example</script>"
	client := append(b4CameraJPEG(t), script...)
	s.put(t, path, []byte(script), true, 400)
	s.put(t, path, b4PNG(t).file, true, 400)
	s.put(t, path, make([]byte, album.PreviewLimit+1), true, 413)
	var large bytes.Buffer
	if err := jpeg.Encode(&large, image.NewGray(image.Rect(0, 0, 2049, 8)), nil); err != nil {
		t.Fatal(err)
	}
	s.put(t, path, large.Bytes(), true, 400)
	s.put(t, path, client, true, 204)
	s.put(t, path, client, true, 204)
	s.get(t, "getAlbumPreview", path, 404)
	s.put(t, path, raw, false, 204)
	s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
	s.process(t)
	for _, op := range []string{"getAlbumPreview", "getAlbumThumb"} {
		got := s.get(t, op, path, 200).Body.Bytes()
		if bytes.Contains(got, []byte(script)) || bytes.Contains(got, []byte("Exif")) || bytes.Contains(got, []byte{255, 225}) {
			t.Fatal("untrusted preview was reused")
		}
	}
	if !bytes.Equal(raw, s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes()) {
		t.Fatal("client preview replaced original")
	}
	png := b4PNG(t).file
	path = s.register(t, png, "雾川.png", nil)
	s.put(t, path, client, true, 204)
	s.put(t, path, png, false, 204)
	s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
	s.process(t)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(s.get(t, "getAlbumPreview", path, 200).Body.Bytes()))
	if err != nil || cfg.Width != 8 || cfg.Height != 4 {
		t.Fatal("client overrode a decodable original")
	}
}

func TestB8DimensionBombAndMalformedImagesKeepOriginalsAfterBoundedRetries(t *testing.T) {
	s := b8Book(t)
	bomb := b4PNG(t).file
	binary.BigEndian.PutUint32(bomb[16:], 15000)
	binary.BigEndian.PutUint32(bomb[20:], 15000)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	deep := bytes.Clone(bomb)
	// Below the pixel cap but much too large for a decoded 16-bit raster.
	binary.BigEndian.PutUint32(deep[16:], 7000)
	binary.BigEndian.PutUint32(deep[20:], 7000)
	deep[24], deep[25] = 16, 6
	binary.BigEndian.PutUint32(deep[29:], crc32.ChecksumIEEE(deep[12:29]))
	for idx, data := range [][]byte{bomb, deep, {255, 216, 255, 225, 255, 255}, []byte("II*\x00\xff\xff\xff\xff"), []byte("\x00\x00\x00\x10ftypheic\x00\x00\x00\x00")} {
		path := s.upload(t, data, "星原.jpg", nil)
		tries := 3
		if idx < 2 {
			tries = 1
		}
		for i := range tries {
			_, err := s.pool.Exec(t.Context(), "UPDATE album_photos SET preview_after=now() WHERE id=$1", b8ID(path))
			testdb.Require(t, err)
			worked, err := s.files.Album.Process(t.Context())
			if !worked || !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("expected failed decode without fallback")
			}
			want := "pending"
			if errors.Is(err, album.ErrDecodeBudget) != (idx < 2) {
				t.Fatal("budget must be checked before decoding the payload")
			}
			if i == tries-1 {
				want = "none"
			}
			wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"state": "ready", "preview": want, "needs_client_preview": want == "none"})
		}
		if more, err := s.files.Album.Process(t.Context()); more || err != nil {
			t.Fatal("unbounded retries")
		}
		s.get(t, "getAlbumThumb", path, 404)
		if !bytes.Equal(data, s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes()) {
			t.Fatal("original was lost")
		}
	}
}

func TestB8ExpiredFinalPreviewLeaseDoesNotStartFourthDecode(t *testing.T) {
	s := b8Book(t)
	path := s.upload(t, b4PNG(t).file, "星原.png", nil)
	_, err := s.pool.Exec(t.Context(), "UPDATE album_photos SET preview_attempts=3,preview_after=now()-interval '1 second' WHERE id=$1", b8ID(path))
	testdb.Require(t, err)
	_, err = s.files.Album.Process(t.Context())
	testdb.Require(t, err)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "none", "state": "ready"})
	s.absent(t, path, album.Thumb, album.Preview)
}

func TestB8HEICWithExifOnlyRotation(t *testing.T) {
	s := b8Book(t)
	jpg := b4CameraJPEG(t)
	end := 4 + int(binary.BigEndian.Uint16(jpg[4:6]))
	chart, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err = heic.Encode(&encoded, chart, heic.EncodeOptions{Exif: jpg[12:end]}); err != nil {
		t.Fatal(err)
	}
	path := s.upload(t, encoded.Bytes(), "雾川.heic", nil)
	s.process(t)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(s.get(t, "getAlbumPreview", path, 200).Body.Bytes()))
	if err != nil || cfg.Width != 320 || cfg.Height != 640 {
		t.Fatalf("EXIF only HEIC orientation %dx%d", cfg.Width, cfg.Height)
	}
}

func TestB8LateHEICPreviewIsPrivateSanitizedAndRecoverable(t *testing.T) {
	s := b8Book(t)
	peer, member := itineraryPeer(t, s.site, s.who, s.book)
	other := &b8Site{s.site, peer, s.book, member}
	for _, terminal := range []bool{false, true} {
		// A HEIC brand without a decodable item, generated for this test.
		data := []byte("\x00\x00\x00\x10ftypheic\x00\x00\x00\x00")
		if terminal {
			data[15] = 1
		}
		path := s.upload(t, data, "星原.heic", object{"width": 4032, "height": 3024})
		// An active transfer may be waiting on a slow client. The worker
		// must not spend a retry while the user is submitting a fallback.
		err := s.files.Album.DB.AlbumLock(t.Context(), b8ID(path), func(ctx context.Context) error {
			worked, e := s.files.Album.Process(ctx)
			if worked || e != nil {
				t.Fatal("claimed a photo whose transfer is still active")
			}
			return nil
		})
		testdb.Require(t, err)
		if terminal {
			_, err := s.pool.Exec(t.Context(), "UPDATE album_photos SET preview_attempts=2 WHERE id=$1", b8ID(path))
			testdb.Require(t, err)
			worked, err := s.files.Album.Process(t.Context())
			if !worked || !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("expected failed HEIC decode")
			}
			wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "none", "needs_client_preview": true})
		}
		raw := append(b4CameraJPEG(t), "untrusted"...)
		other.put(t, path, raw, true, 404)
		s.put(t, path, []byte("invalid"), true, 400)
		s.put(t, path, raw, true, 204)
		s.get(t, "getAlbumPreview", path, 404)
		var clientOnly bool
		testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT client_only FROM album_photos WHERE id=$1", b8ID(path)).Scan(&clientOnly))
		if clientOnly != terminal {
			t.Fatal("the terminal decoder should not be retried")
		}
		s.process(t)
		wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"preview": "ready", "needs_client_preview": false, "width": 4032, "height": 3024, "version": 2})
		for _, op := range []string{"getAlbumThumb", "getAlbumPreview"} {
			b := other.get(t, op, path, 200).Body.Bytes()
			if bytes.Contains(b, []byte("Exif")) || bytes.Contains(b, []byte("untrusted")) {
				t.Fatal("private metadata in client fallback")
			}
			if _, err := jpeg.Decode(bytes.NewReader(b)); err != nil {
				t.Fatal(err)
			}
		}
		s.put(t, path, []byte("invalid"), true, 204)
		if !bytes.Equal(data, s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes()) {
			t.Fatal("changed original")
		}
	}
}
