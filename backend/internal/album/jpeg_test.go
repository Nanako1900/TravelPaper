package album

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestAlbumJPEGFrameCosts(t *testing.T) {
	// A synthetic 6000 x 4000 SOF suffices. Include marker fill and a
	// misleading SOF inside an APP segment; never allocate the raster.
	for _, tc := range []struct {
		name     string
		marker   byte
		sampling []byte
		model    color.Model
		want     int64
	}{
		{"gray", 0xc0, []byte{0x22}, color.GrayModel, 24_000_000},
		{"baseline 420", 0xc0, []byte{0x22, 0x11, 0x11}, color.YCbCrModel, 36_000_000},
		{"sequential 422", 0xc1, []byte{0x21, 0x11, 0x11}, color.YCbCrModel, 48_000_000},
		{"RGB conversion", 0xc0, []byte{0x11, 0x11, 0x11}, color.RGBAModel, 168_000_000},
		{"progressive 420", 0xc2, []byte{0x22, 0x11, 0x11}, color.YCbCrModel, 180_000_000},
		{"progressive 444", 0xc2, []byte{0x11, 0x11, 0x11}, color.YCbCrModel, 360_000_000},
		{"progressive CMYK", 0xc2, []byte{0x11, 0x11, 0x11, 0x11}, color.CMYKModel, 576_000_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := image.Config{ColorModel: tc.model, Width: 6000, Height: 4000}
			n := len(tc.sampling)
			if n < 1 || n > 4 {
				t.Fatal("bad fixture")
				return
			}
			data := []byte{0xff, 0xd8, 0xff, 0xe1, 0, 4, 0xff, 0xc2, 0xff, 0xff, tc.marker, 0, 8 + 3*byte(n), 8, 0x0f, 0xa0, 0x17, 0x70, byte(n)}
			id := byte(1)
			for _, hv := range tc.sampling {
				data = append(data, id, hv, 0)
				id++
			}
			size, err := jpegFrameBytes(bytes.NewReader(data), cfg)
			if err != nil || size != tc.want {
				t.Fatalf("got %d bytes, %v, want %d", size, err, tc.want)
			}
			for end := range len(data) {
				if _, e := jpegFrameBytes(bytes.NewReader(data[:end]), cfg); e == nil {
					t.Fatalf("accepted %d-byte prefix", end)
				}
			}
		})
	}
}

func TestAlbumCameraDecodeLimits(t *testing.T) {
	for _, typ := range []string{"image/jpeg", "image/heic", "image/heif"} {
		limit := frameLimit(typ, color.NRGBAModel, heifLayout{total: 12 << 20}, 12<<20)
		if limit < 5712*4284 || limit >= 8064*6048 {
			t.Errorf("unexpected %s frame limit %d", typ, limit)
		}
	}
	// Pad to whole 16 x 16 MCUs even if just one pixel spills over.
	sof := []byte{8, 0, 16, 0, 17, 3, 1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0}
	cfg := image.Config{ColorModel: color.YCbCrModel, Width: 17, Height: 16}
	if n, err := jpegSurface(sof, cfg, false); err != nil || n != 2*6*64 {
		t.Fatal("forgot MCU padding")
	}
	sof[7] = 0
	if _, err := jpegSurface(sof, cfg, false); err == nil {
		t.Fatal("accepted invalid sampling")
	}
}
