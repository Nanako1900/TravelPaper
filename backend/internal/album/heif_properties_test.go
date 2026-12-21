package album

import (
	"encoding/binary"
	"image"
	"testing"

	"github.com/gen2brain/h265/heic"
)

func TestHEIFOnlyTransformsPrimaryImage(t *testing.T) {
	box := func(kind string, b []byte) []byte {
		size := 8 + len(b)
		if size < 8 || size > 1024 {
			t.Fatal("oversized fixture")
			return nil
		}
		head := binary.BigEndian.AppendUint32(nil, uint32(size))
		return append(append(head, kind...), b...)
	}
	// Association indices count all properties, even those we don't use.
	props := append(box("free", nil), box("irot", []byte{3})...)
	props = append(props, box("imir", []byte{1})...)
	props = append(props, box("irot", []byte{1})...)
	for _, tc := range []struct {
		name                  string
		primary, associations []byte
		tag                   int
	}{
		{"thumbnail only", []byte{0, 0, 0, 0, 0, 1}, []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 2, 1, 4}, 0},
		{"essential rotation", []byte{0, 0, 0, 0, 0, 1}, []byte{0, 0, 0, 0, 0, 0, 0, 2, 0, 1, 1, 0x82, 0, 2, 1, 4}, 6},
		{"mirror after rotation", []byte{1, 0, 0, 0, 1, 0, 0, 1}, []byte{1, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0, 1, 2, 0x80, 2, 0, 3}, 5},
		{"mirror only", []byte{0, 0, 0, 0, 0, 1}, []byte{0, 0, 0, 1, 0, 0, 0, 1, 0, 1, 1, 0x80, 3}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			iprp := box("iprp", append(box("ipma", tc.associations), box("ipco", props)...))
			var info heifLayout
			if !info.parseMeta(append(iprp, box("pitm", tc.primary)...), 1024) || info.orientation != tc.tag {
				t.Fatalf("got orientation %d, want %d", info.orientation, tc.tag)
			}
			for n := range len(tc.associations) {
				if heifAssociations(tc.associations[:n], func(uint32, uint16) {}) {
					t.Errorf("accepted %d-byte prefix", n)
				}
			}
		})
	}
}

func TestHEIFNativePreviewRangeAndAlpha(t *testing.T) {
	plane := image.NewYCbCr(image.Rect(0, 0, 4, 1), image.YCbCrSubsampleRatio422)
	copy(plane.Y, []byte{16, 235, 63, 63})
	copy(plane.Cb, []byte{128, 102})
	copy(plane.Cr, []byte{128, 240})
	native, e := displayPlanes(plane, heic.ColorInfo{Matrix: 6, FullRange: true})
	if e != nil || native != plane {
		t.Fatal("unnecessary RGB conversion")
	}
	withAlpha := &image.NYCbCrA{YCbCr: *plane, A: []byte{255, 255, 255, 128}, AStride: 4}
	img, err := displayPlanes(withAlpha, heic.ColorInfo{Matrix: 1})
	if err != nil {
		t.Fatal(err)
	}
	black, _, _, _ := img.At(0, 0).RGBA()
	white, _, _, _ := img.At(1, 0).RGBA()
	red, g, b, a := img.At(2, 0).RGBA()
	half, _, _, alpha := img.At(3, 0).RGBA()
	if black != 0 || white != 65535 || red < 65000 || g > 500 || b > 500 || a != 65535 || half > alpha || half < 32500 || alpha != 32896 {
		t.Fatalf("expected video-range black/white and BT.709 red, got %d %d (%d %d %d %d) (%d %d)", black, white, red, g, b, a, half, alpha)
	}
}
