package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/jpeg"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/raster"
)

// IFD0 contains orientation 6 and a GPS IFD pointer. The GPS IFD contains
// an ASCII GPSProcessingMethod marker, without any real location data.
const tiff = "II*\x00\x08\x00\x00\x00" +
	"\x02\x00" +
	"\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00" +
	"\x25\x88\x04\x00\x01\x00\x00\x00\x26\x00\x00\x00" +
	"\x00\x00\x00\x00" +
	"\x01\x00" +
	"\x1b\x00\x07\x00\x0c\x00\x00\x00\x38\x00\x00\x00" +
	"\x00\x00\x00\x00ASCII\x00\x00\x00GPS\x00"

func phoneJPEG(t *testing.T) []byte {
	t.Helper()
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(src, src.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(0, 0, 16, 16), image.Black, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	const exif = "Exif\x00\x00" + tiff
	segment := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, 0xe1}, uint16(len(exif)+2))
	segment = append(segment, exif...)
	segment = append(segment, buf.Bytes()[2:]...)
	return append(segment, []byte("trailing-data")...)
}

func TestJPEGAppliesOrientationAndStripsGPS(t *testing.T) {
	data := phoneJPEG(t)
	for _, photo := range []bool{false, true} {
		f, err := Process(t.Context(), data, "image/jpeg", photo)
		if err != nil || f.MIME != "image/jpeg" || len(f.Pages) != 1 {
			t.Fatalf("bad JPEG conversion, error %v", err)
		}
		for _, part := range [][]byte{f.Content, f.Thumb, f.Pages[0]} {
			if bytes.Contains(part, []byte("GPS")) || bytes.Contains(part, []byte("Exif")) ||
				bytes.Contains(part, []byte("trailing-data")) {
				t.Fatal("retained location metadata or trailing data")
			}
			img := jpegImage(t, part, 16, 32)
			top, _, _, _ := img.At(8, 4).RGBA()
			bottom, _, _, _ := img.At(8, 28).RGBA()
			if top > 0x1000 || bottom < 0xf000 {
				t.Fatal("phone image did not rotate clockwise")
			}
		}
	}
}

func TestPNGAndWebPStripGPSAfterRotating(t *testing.T) {
	p := pngChunk(t, pngData(t, image.NewGray(image.Rect(0, 0, 2, 1))), "eXIf", []byte(tiff))
	meta := binary.LittleEndian.AppendUint32([]byte("EXIF"), uint32(len(tiff)))
	w := extendedWebP(t, 8, append(meta, tiff...))
	for _, data := range [][]byte{p, w} {
		f, err := Process(t.Context(), data, "", false)
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range [][]byte{f.Content, f.Thumb, f.Pages[0]} {
			img, _, decErr := image.Decode(bytes.NewReader(part))
			if decErr != nil || img.Bounds() != image.Rect(0, 0, 1, 2) || bytes.Contains(part, []byte("GPS")) {
				t.Fatalf("expected rotated pixels with no location data, error %v", decErr)
			}
		}
	}
}

func TestAllOrientationTags(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, "abcdef")
	for i, want := range []string{"abcdef", "cbafed", "fedcba", "defabc", "adbecf", "daebfc", "fcebda", "cfbead"} {
		img := raster.Orient(src, i+1)
		gray := image.NewGray(img.Bounds())
		draw.Draw(gray, gray.Bounds(), img, image.Point{}, draw.Src)
		if string(gray.Pix) != want {
			t.Errorf("orientation %d got %q, want %q", i+1, gray.Pix, want)
		}
	}
}

func TestEXIFByteOrdersAndInvalidIFD(t *testing.T) {
	big := []byte("MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x08\x00\x00")
	if exifOrientation(big) != 8 {
		t.Fatal("missed big-endian EXIF")
	}
	unknown := bytes.Clone(big)
	unknown[19] = 9
	badOffset := bytes.Clone(big)
	binary.BigEndian.PutUint32(badOffset[4:], 0xffffffff)
	for _, bad := range [][]byte{nil, big[:8], big[:19], unknown, badOffset} {
		if exifOrientation(bad) != 1 {
			t.Fatal("expected no transform for malformed or unknown orientation")
		}
	}
}
