package album

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/gen2brain/h265/heic"
	"github.com/gen2brain/h265/hevc"
)

func be16(values ...uint16) (b []byte) {
	for _, v := range values {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	return b
}

func be32(values ...uint32) (b []byte) {
	for _, v := range values {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	return b
}

func fixtureLen(t *testing.T, n int) uint32 {
	t.Helper()
	if n < 0 || n > 1<<20 {
		t.Fatal("oversized fixture")
		return 0
	}
	return uint32(n)
}

func heifTestBox(t *testing.T, kind string, parts ...[]byte) []byte {
	t.Helper()
	body := bytes.Join(parts, nil)
	return append(append(be32(fixtureLen(t, 8+len(body))), kind...), body...)
}

// A HEIC with one coded item, linked to properties 1 and prop.
func heicWithProperties(t *testing.T, size image.Point, sample []byte, prop byte, properties ...[]byte) []byte {
	t.Helper()
	box := func(kind string, parts ...[]byte) []byte { return heifTestBox(t, kind, parts...) }
	build := func(off uint32) []byte {
		return bytes.Join([][]byte{
			box("ftyp", []byte("heic\x00\x00\x00\x00mif1heic")),
			box("meta", be32(0),
				box("pitm", be32(0), be16(1)),
				box("iloc", be32(0), []byte{0x44, 0}, be16(1, 1, 0, 1), be32(off, fixtureLen(t, len(sample)))),
				box("iinf", be32(0), be16(1), box("infe", be32(2<<24), be16(1, 0), []byte("hvc1\x00"))),
				box("iprp",
					box("ipco", properties...),
					box("ipma", be32(0, 1), be16(1), []byte{2, 1, prop}))),
			box("mdat", sample),
		}, nil)
	}
	data := build(fixtureLen(t, len(build(0))-len(sample)))
	cfg, err := heic.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != size.X || cfg.Height != size.Y {
		t.Fatalf("the decoder cannot open the fixture: %v, %v", cfg, err)
	}
	return data
}

// The coded data and configuration of a gray picture.
func codedGray(t *testing.T, size image.Point, depth int) (sample, record []byte) {
	t.Helper()
	var b bytes.Buffer
	if err := heic.Encode(&b, image.NewGray(image.Rectangle{Max: size}), heic.EncodeOptions{BitDepth: depth}); err != nil {
		t.Fatal(err)
	}
	src := source{ctx: t.Context(), files: &matrixFiles{original: b.Bytes()}, p: Photo{MIME: "image/heic", Size: int64(b.Len())}}
	defer src.Close()
	h, ok := heifHeader(src.Reader())
	_, sample, found := bytes.Cut(b.Bytes(), []byte("mdat"))
	if !ok || !found || len(h.configs) != 1 {
		t.Fatal("unexpected encoder output")
	}
	for _, config := range h.configs {
		record = config
	}
	return sample, record
}

func decodeFixture(t *testing.T, data []byte) (image.Image, error, error) {
	t.Helper()
	src := source{ctx: t.Context(), files: &matrixFiles{original: data}, p: Photo{MIME: "image/heic", Size: int64(len(data))}}
	defer src.Close()
	h, ok := heifHeader(src.Reader())
	if !ok {
		t.Fatal("unexpected HEIF layout")
	}
	preflight := h.checkHEVC(src.Reader())
	img, _, err := decode(&src)
	return img, preflight, err
}

// The preflight must number properties the way the decoder does, or it
// checks one configuration while the decoder uses another.
func TestHEIFPropertyOrderMatchesDecoder(t *testing.T) {
	size := image.Pt(3200, 2208)
	if size.X*size.Y <= frameLimit("image/heic", color.NRGBAModel, heifLayout{deep: true}, 0) {
		t.Fatal("the fixture must exceed the deep limit")
	}
	_, eight, _ := generatedHEVC(t, 8)
	short := bytes.Clone(eight[:23]) // 2-byte lengths, no parameter sets
	short[21], short[22] = short[21]&^3|1, 0

	media, record := codedGray(t, size, 10)
	config, err := hevc.ParseConfig(record)
	if err != nil {
		t.Fatal(err)
	}
	units := append([][]byte{{0x46, 1}}, config.NALUnits...)
	for len(media) > 4 {
		n := int(binary.BigEndian.Uint32(media))
		units, media = append(units, media[4:4+n]), media[4+n:]
	}
	var sample []byte
	for _, u := range units {
		n := fixtureLen(t, len(u))
		if n > 65535 {
			t.Fatal("oversized fixture")
		}
		sample = append(append(sample, be32(n)[2:]...), u...)
	}
	pad := 4 + int(binary.BigEndian.Uint32(sample)) - len(sample)
	if pad < 0 {
		t.Fatal("oversized fixture")
	}
	sample = append(sample, make([]byte, pad)...)

	data := heicWithProperties(t, size, sample, 3,
		heifTestBox(t, "uuid", make([]byte, 16)),
		heifTestBox(t, "ispe", be32(0, fixtureLen(t, size.X), fixtureLen(t, size.Y))),
		heifTestBox(t, "hvcC", eight), heifTestBox(t, "hvcC", short))
	img, preflight, err := decodeFixture(t, data)
	if !errors.Is(preflight, ErrDecodeBudget) {
		t.Errorf("preflight returned %v, want ErrDecodeBudget", preflight)
	}
	if img != nil || !errors.Is(err, ErrDecodeBudget) {
		t.Errorf("decode returned %T, %v, want nil, ErrDecodeBudget", img, err)
	}
}

func TestHEIFVendorPropertyStillPreviews(t *testing.T) {
	size := image.Pt(128, 64)
	sample, record := codedGray(t, size, 8)
	vendor := heifTestBox(t, "uuid", make([]byte, 16))
	ispe := heifTestBox(t, "ispe", be32(0, fixtureLen(t, size.X), fixtureLen(t, size.Y)))
	config := heifTestBox(t, "hvcC", record)
	for _, tc := range []struct {
		name  string
		props [][]byte
	}{
		{"first", [][]byte{vendor, ispe, config}},
		{"between", [][]byte{ispe, vendor, config}},
		{"last", [][]byte{ispe, config, vendor}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, preflight, err := decodeFixture(t, heicWithProperties(t, size, sample, 2, tc.props...))
			if preflight != nil || err != nil {
				t.Fatalf("got %v, %v", preflight, err)
			}
			if img.Bounds().Size() != size {
				t.Fatalf("unexpected size %v", img.Bounds())
			}
			if _, err := encode(img, 2048, 0); err != nil {
				t.Fatal(err)
			}
		})
	}
}
