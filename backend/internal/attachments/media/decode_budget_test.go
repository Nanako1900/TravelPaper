package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"testing"
)

// Keep validated frame headers but omit the pixel stream. An over-budget
// header must fail before pixel decoding, while an affordable one should
// reach the decoder and report an invalid file. No large test rasters.
func budgetJPEG(t *testing.T, marker, sampling byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	sof, scan := bytes.Index(data, []byte{0xff, 0xc0}), bytes.Index(data, []byte{0xff, 0xda})
	if sof < 0 || scan < sof+19 {
		t.Fatal("missing JPEG frame or scan")
	}
	data[sof+1], data[sof+11] = marker, sampling
	binary.BigEndian.PutUint16(data[sof+5:], 4000)
	binary.BigEndian.PutUint16(data[sof+7:], 6000)
	return data[:scan+4]
}

func budgetPNG(t *testing.T, depth, interlace byte) []byte {
	t.Helper()
	data := pngData(t, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	binary.BigEndian.PutUint32(data[16:], 6500)
	binary.BigEndian.PutUint32(data[20:], 4000)
	data[24], data[28] = depth, interlace
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return append(data[:33], data[len(data)-12:]...)
}

func budgetWebP(t *testing.T, width uint32) []byte {
	t.Helper()
	data := extendedWebP(t, 0, nil)
	// The VP8X canvas is checked before the embedded two-pixel frame.
	binary.LittleEndian.PutUint32(data[24:], width-1)
	binary.LittleEndian.PutUint16(data[27:], 4096-1)
	return data
}

func TestAttachmentDecodeBudgetPrecedesPixelDecode(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		over bool
	}{
		{"progressive JPEG 444", budgetJPEG(t, 0xc2, 0x11), true},
		{"progressive JPEG 420", budgetJPEG(t, 0xc2, 0x22), false},
		{"baseline JPEG 444", budgetJPEG(t, 0xc0, 0x11), false},
		{"16-bit PNG", budgetPNG(t, 16, 0), true},
		{"Adam7 PNG", budgetPNG(t, 8, 1), true},
		{"ordinary PNG", budgetPNG(t, 8, 0), false},
		{"WebP at 192 MiB", budgetWebP(t, 4096), false},
		{"WebP over 192 MiB", budgetWebP(t, 4097), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, kind, err := image.DecodeConfig(bytes.NewReader(tc.data))
			if err != nil || !validSize(cfg.Width, cfg.Height) {
				t.Fatalf("invalid fixture header %v: %v", cfg, err)
			}
			for _, photo := range []bool{false, true} {
				if !tc.over {
					requireInvalid(t, tc.data, "image/"+kind, photo, "file")
					continue
				}
				f, err := Process(t.Context(), tc.data, "image/"+kind, photo)
				if !errors.Is(err, ErrTooLarge) || f.Content != nil || f.Thumb != nil || f.Pages != nil {
					t.Errorf("photo=%t: expected decode budget rejection with no output, got %v", photo, err)
				}
			}
		})
	}
}
