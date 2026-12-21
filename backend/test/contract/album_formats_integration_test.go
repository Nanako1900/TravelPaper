//go:build integration

package contract_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"mime"
	"net/http"
	"strings"
	"testing"

	"github.com/gen2brain/h265/heic"
	"golang.org/x/image/tiff"
)

type b8Image struct {
	name, mime string
	data       []byte
}

// Synthetic directory offsets and JPEG APP1 lengths fit in 16 bits.
func b8TagSize(t *testing.T, n int) uint16 {
	t.Helper()
	if n < 0 || n > 65535 {
		t.Fatal("synthetic image tag out of range")
		return 0
	}
	return uint16(n)
}

// Append an IFD to our generated little-endian TIFF, retaining all pixel offsets.
// DateTimeOriginal has no offset and is interpreted in the book's time zone.
func b8TIFF(t *testing.T, img image.Image, raw bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := tiff.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	le := binary.LittleEndian
	start := int(le.Uint32(b[4:]))
	count := int(le.Uint16(b[start:]))
	entries := bytes.Clone(b[start+2 : start+2+count*12])
	at := len(b)
	b = append(b, "2099:01:02 01:02:03\x00"...)
	le.PutUint32(b[4:], uint32(b8TagSize(t, len(b))))
	extra := 1
	if raw {
		extra++
	}
	b = le.AppendUint16(b, b8TagSize(t, count+extra))
	b = append(b, entries...)
	b = append(b, 3, 0x90, 2, 0, 20, 0, 0, 0)
	b = le.AppendUint32(b, uint32(b8TagSize(t, at)))
	if raw {
		b = append(b, 0x12, 0xc6, 1, 0, 4, 0, 0, 0, 1, 4, 0, 0)
	}
	return append(b, 0, 0, 0, 0)
}

func b8Images(t *testing.T) []b8Image {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(32, 0, 64, 32), image.White, image.Point{}, draw.Src)
	var g, h bytes.Buffer
	if err := gif.Encode(&g, img, nil); err != nil {
		t.Fatal(err)
	}
	tagged := b8TIFF(t, img, false)
	// Both HEIF samples are generated here from this two-tone chart using
	// the pure Go encoder. The second advertises only the generic HEIF brand.
	if err := heic.Encode(&h, img, heic.EncodeOptions{Exif: tagged}); err != nil {
		t.Fatal(err)
	}
	generic := bytes.Clone(h.Bytes())
	end := binary.BigEndian.Uint32(generic)
	copy(generic[:end], bytes.ReplaceAll(generic[:end], []byte("heic"), []byte("mif1")))
	// A synthetic 16x8 red canvas, generated with ffmpeg's color filter
	// and encoded with cwebp -lossless. No external media.
	webp, err := base64.StdEncoding.DecodeString("UklGRhwAAABXRUJQVlA4TA8AAAAvD8ABAAcQ9Y/+ByKi/wEA")
	if err != nil {
		t.Fatal(err)
	}
	jpegData := b4CameraJPEG(t)
	// Separate APP1 with synthetic capture time. The GPS/orientation sample
	// is also tested on its own to exercise its original EXIF directory.
	block := append([]byte("Exif\x00\x00"), tagged...)
	stamp := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, 0xe1}, b8TagSize(t, len(block)+2))
	stamp = append(stamp, block...)
	stamp = append(stamp, jpegData[2:]...)
	return []b8Image{
		{"雾川.jpg", "image/jpeg", stamp},
		{"雾川.heic", "image/heic", h.Bytes()},
		{"星原.heif", "image/heif", generic},
		{"星原.png", "image/png", b4PNG(t).file},
		{"雾川.webp", "image/webp", webp},
		{"星原.gif", "image/gif", g.Bytes()},
		{"雾川.tif", "image/tiff", tagged},
		{"星原.dng", "image/x-adobe-dng", b8TIFF(t, img, true)},
		{"雾川 1.jpg", "application/octet-stream", []byte("<!DOCTYPE html><title>示例之旅</title>")},
	}
}

func TestB8EachFormatOriginalAndRangeOnBothStores(t *testing.T) {
	samples := b8Images(t)
	for _, storage := range []string{"local", "s3"} {
		t.Run(storage, func(t *testing.T) {
			s := b8Book(t)
			if storage == "s3" {
				s.files.Album.Files = b8S3(t)
			}
			for _, sample := range samples {
				t.Run(sample.mime, func(t *testing.T) {
					path := s.upload(t, sample.data, sample.name, object{"taken_at": "2099-01-04T16:00:00Z"})
					p := s.call(t, s.who, "getAlbumPhoto", path, "", 200).body
					wantFields(t, p, object{"filename": sample.name, "size": len(sample.data), "mime": sample.mime})
					switch sample.mime {
					case "image/jpeg", "image/heic", "image/heif", "image/tiff", "image/x-adobe-dng":
						wantFields(t, p, object{"date": "2099-01-02", "taken_at": "2099-01-01T16:02:03Z", "taken_at_source": "embedded"})
					default:
						wantFields(t, p, object{"date": "2099-01-05", "taken_at_source": "client"})
					}
					r := s.get(t, "downloadAlbumOriginal", path, 200)
					if !bytes.Equal(r.Body.Bytes(), sample.data) {
						t.Fatal("original changed")
					}
					h := r.Header()
					disposition, args, e := mime.ParseMediaType(h.Get("Content-Disposition"))
					if e != nil || disposition != "attachment" || args["filename"] != sample.name || !strings.Contains(h.Get("Content-Disposition"), "filename*=UTF-8''") ||
						h.Get("Content-Type") != "application/octet-stream" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || h.Get("Cache-Control") != "private, no-store" {
						t.Fatal("unsafe original headers")
					}
					part := s.get(t, "downloadAlbumOriginal", path, 206, "Range", "bytes=1-4")
					if !bytes.Equal(part.Body.Bytes(), sample.data[1:5]) {
						t.Fatal("unexpected partial response")
					}
					suffix := s.get(t, "downloadAlbumOriginal", path, 206, "Range", "bytes=-3")
					if !bytes.Equal(suffix.Body.Bytes(), sample.data[len(sample.data)-3:]) {
						t.Fatal("unexpected suffix")
					}
					s.get(t, "downloadAlbumOriginal", path, 416, "Range", "bytes=99999999-")
					if sample.mime == "image/x-adobe-dng" || sample.mime == "application/octet-stream" {
						return
					}
					s.process(t)
					for _, op := range []string{"getAlbumThumb", "getAlbumPreview"} {
						preview := s.get(t, op, path, 200)
						if _, e = jpeg.Decode(bytes.NewReader(preview.Body.Bytes())); e != nil || preview.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
							t.Fatal("missing private JPEG preview")
						}
						s.get(t, op, path, http.StatusNotModified, "If-None-Match", preview.Header().Get("ETag"))
					}
				})
			}
		})
	}
}
