package album

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/gen2brain/h265/heic"
)

// Append one 64x64 picture track. Its hvcC declares 8 bits, but its SPS
// and sample are the encoder's original 10-bit data.
func withHEIFTrack(t *testing.T, still []byte) []byte {
	t.Helper()
	file, config, _ := generatedHEVC(t, 10)
	_, sample, ok := bytes.Cut(file, []byte("mdat"))
	if !ok || len(sample) == 0 {
		t.Fatal("unexpected HEIC fixture")
	}
	config[17] &= 0xf8
	config[18] &= 0xf8

	words := func(values ...uint32) (b []byte) {
		for _, v := range values {
			b = binary.BigEndian.AppendUint32(b, v)
		}
		return b
	}
	size := func(n int) uint32 {
		if n < 0 || n > 65535 {
			t.Fatal("oversized fixture")
			return 0
		}
		return uint32(n)
	}
	box := func(kind string, parts ...[]byte) []byte {
		body := bytes.Join(parts, nil)
		return append(append(words(size(8+len(body))), kind...), body...)
	}
	entry := make([]byte, 78)
	entry[25], entry[27] = 64, 64
	table := box("stbl",
		box("stsd", words(0, 1), box("hvc1", entry, box("hvcC", config))),
		box("stsz", words(0, size(len(sample)), 1)),
		box("stsc", words(0, 1, 1, 1, 1)),
		box("stco", words(0, 1, size(len(still)+8))))
	media := box("mdia", box("mdhd", words(0, 0, 0, 1)),
		box("hdlr", words(0, 0), []byte("pict")), box("minf", table))
	data := bytes.Join([][]byte{still, box("mdat", sample), box("moov", box("trak", media))}, nil)
	cfg, err := heic.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.ColorModel != color.NRGBAModel || cfg.Width != 64 || cfg.Height != 64 {
		t.Fatalf("expected an 8-bit track declaration, got %v, %v", cfg, err)
	}
	return data
}

func TestHEIFRejectsUncheckedTrackBeforeDecode(t *testing.T) {
	still, _, _ := generatedHEVC(t, 8)
	// Preserve iloc offsets by replacing boxes with same-sized padding.
	missing := bytes.Replace(still, []byte("pitm"), []byte("free"), 1)
	empty := bytes.Replace(missing, []byte("iinf"), []byte("free"), 1)
	empty = bytes.Replace(empty, []byte("iprp"), []byte("free"), 1)
	unsupported := bytes.Replace(still, []byte("pixi"), []byte("free"), 1)
	for _, tc := range []struct {
		name  string
		data  []byte
		coded int
	}{
		{"no coded item or track", empty, 0},
		{"no coded item", withHEIFTrack(t, empty), 0},
		{"missing primary", withHEIFTrack(t, missing), 1},
		{"unsupported essential property", withHEIFTrack(t, unsupported), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Photo{MIME: "image/heic", Size: int64(len(tc.data))}
			src := source{ctx: t.Context(), files: &matrixFiles{original: tc.data}, p: p}
			defer src.Close()
			h, ok := heifHeader(src.Reader())
			if !ok || len(h.coded) != tc.coded || h.deep {
				t.Fatal("unexpected HEIF layout")
			}
			if err := h.checkHEVC(src.Reader()); !errors.Is(err, ErrDecodeBudget) {
				t.Errorf("preflight returned %v, want ErrDecodeBudget", err)
			}
			if img, _, err := decode(&src); img != nil || !errors.Is(err, ErrDecodeBudget) {
				t.Errorf("decode returned %T, %v, want nil, ErrDecodeBudget", img, err)
			}
		})
	}
}

func TestHEIFStillAndGridPreview(t *testing.T) {
	for _, tc := range []struct {
		name string
		tile int
	}{{"still", 0}, {"grid", 64}} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			rect := image.Rect(0, 0, 128, 64)
			if err := heic.Encode(&b, image.NewGray(rect), heic.EncodeOptions{Tile: tc.tile}); err != nil {
				t.Fatal(err)
			}
			p := Photo{MIME: "image/heic", Size: int64(b.Len())}
			src := source{ctx: t.Context(), files: &matrixFiles{original: b.Bytes()}, p: p}
			defer src.Close()
			img, tag, err := decode(&src)
			if err != nil || img.Bounds() != rect {
				t.Fatalf("unexpected HEIC output: %T, %v", img, err)
			}
			if _, err = encode(img, 2048, tag); err != nil {
				t.Fatal(err)
			}
		})
	}
}
