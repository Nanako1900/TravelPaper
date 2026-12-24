package album

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/gen2brain/h265/heic"
)

// Synthetic 128x128 gradients from x265 4.1, without its SEI.
var (
	// One picture in two slices.
	slicedConfig = []string{
		"QAEMAf//A3AAAAMAkAAAAwAAAwAelZgJ",
		"QgEBA3AAAAMAkAAAAwAAAwAeoBAgIFllZqvK4BAAAD6AAAA+gIA=",
		"RAHBcaIS",
	}
	slicedPicture = []string{
		"KAGvCxC4MWD1RFS1ptj0FFG6wdXd2k6/g94AvoEGDRPQxcXJSv0a4MEOFw6MTLrIdDRXQA==",
		"KAEwPCxC4MWA9URUtabY9BRRusHV3dpOv4PeAL6BBg0T0MXFyUr9GuDBDhcOjEy6yHQ0V0A=",
	}
	// The last picture of a sequence, without the ones it refers to.
	sequenceConfig = []string{
		"QAEMAf//AWAAAAMAkAAAAwAAAwAemoCQ",
		"QgEBAWAAAAMAkAAAAwAAAwAeoBAgIFlmqryuAQAAAwPoAAADA+gI",
		"RAHBcaMS",
	}
	sequencePicture = []string{
		"AgHQKN//yxDABgmCCSzKhnD7pKY1fXfsY+lQ272k8JI0E6ZS8waMqaCfpAeZOJAHpWibPA172ieU1uGABO7w",
	}
)

func hevcUnits(t *testing.T, encoded ...string) (units [][]byte) {
	t.Helper()
	for _, s := range encoded {
		u, err := base64.StdEncoding.DecodeString(s)
		if err != nil || len(u) < 3 {
			t.Fatal("bad fixture", err)
		}
		units = append(units, u)
	}
	return units
}

func hevcSample(t *testing.T, units ...[]byte) (b []byte) {
	t.Helper()
	for _, u := range units {
		b = append(append(b, be32(fixtureLen(t, len(u)))...), u...)
	}
	return b
}

// An hvcC record for 8-bit 4:2:0 with 4-byte lengths, one array per unit.
func hevcRecord(t *testing.T, units ...[]byte) []byte {
	t.Helper()
	_, record, _ := generatedHEVC(t, 8)
	b := append(bytes.Clone(record[:22]), be32(fixtureLen(t, len(units)))[3])
	for _, u := range units {
		b = append(append(b, u[0]>>1&63, 0, 1), be32(fixtureLen(t, len(u)))[2:]...)
		b = append(b, u...)
	}
	return b
}

func TestHEIFPicturesPerItem(t *testing.T) {
	size := image.Pt(128, 128)
	sliced, picture := hevcUnits(t, slicedConfig...), hevcUnits(t, slicedPicture...)
	sequence, dependent := hevcUnits(t, sequenceConfig...), hevcUnits(t, sequencePicture...)
	// The decoder ignores other layers, so they don't count.
	layer := bytes.Clone(picture[0])
	layer[1] |= 1 << 3
	for _, tc := range []struct {
		name           string
		config, sample [][]byte
		reject         bool
	}{
		{"one picture in two slices", sliced, picture, false},
		{"another layer", sliced, append([][]byte{picture[0], picture[1]}, layer), false},
		{"two pictures", sliced, append(slices.Clone(picture), picture...), true},
		{"a picture in the configuration", append(slices.Clone(sliced), picture...), picture, true},
		{"missing references", sequence, dependent, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := heicWithProperties(t, size, hevcSample(t, tc.sample...), 2,
				heifTestBox(t, "ispe", be32(0, 128, 128)), heifTestBox(t, "hvcC", hevcRecord(t, tc.config...)))
			checkPreview(t, data, size, tc.reject)
		})
	}
}

func TestHEIFPicturesPerTile(t *testing.T) {
	size := image.Pt(128, 64)
	var b bytes.Buffer
	if err := heic.Encode(&b, image.NewGray(image.Rectangle{Max: size}), heic.EncodeOptions{Tile: 64}); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	checkPreview(t, data, size, false)

	src := source{ctx: t.Context(), files: &matrixFiles{original: data}, p: Photo{MIME: "image/heic", Size: int64(len(data))}}
	defer src.Close()
	h, ok := heifHeader(src.Reader())
	if !ok || len(h.coded) != 2 {
		t.Fatal("expected two tiles")
	}
	first, second := h.items[h.coded[0]].spans[0], h.items[h.coded[1]].spans[0]
	if first.off+first.size != second.off {
		t.Fatal("expected adjacent tiles")
	}
	// Stretch the first tile over the second one's picture.
	entry := binary.BigEndian.AppendUint64(nil, first.off<<32|first.size)
	at := bytes.Index(data, entry)
	if at < 0 || bytes.Count(data, entry) != 1 {
		t.Fatal("unexpected item location")
	}
	binary.BigEndian.PutUint64(data[at:], first.off<<32|(first.size+second.size))
	checkPreview(t, data, size, true)
}

func checkPreview(t *testing.T, data []byte, size image.Point, reject bool) {
	t.Helper()
	img, preflight, err := decodeFixture(t, data)
	if reject {
		if !errors.Is(preflight, ErrDecodeBudget) || img != nil || !errors.Is(err, ErrDecodeBudget) {
			t.Fatalf("got %v, %T, %v, want ErrDecodeBudget before decoding", preflight, img, err)
		}
		return
	}
	if preflight != nil || err != nil {
		t.Fatalf("got %v, %v", preflight, err)
	}
	if img.Bounds().Size() != size {
		t.Fatalf("unexpected size %v", img.Bounds())
	}
}
