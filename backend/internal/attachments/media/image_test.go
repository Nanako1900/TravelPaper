package media

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
)

func TestPNGAlphaAndPreviewBackground(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(src, image.Rect(16, 0, 32, 16), image.Black, image.Point{}, draw.Src)
	data := pngData(t, src)
	for _, photo := range []bool{false, true} {
		f, err := Process(t.Context(), data, "image/png", photo)
		if err != nil || f.MIME != "image/png" || len(f.Pages) != 1 {
			t.Fatalf("expected PNG and one preview, got MIME %q and error %v", f.MIME, err)
		}
		content, err := png.Decode(bytes.NewReader(f.Content))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, a := content.At(0, 0).RGBA(); a != 0 {
			t.Fatal("transparency was lost")
		}
		for _, encoded := range [][]byte{f.Thumb, f.Pages[0]} {
			preview := jpegImage(t, encoded, 32, 16)
			white, _, _, _ := preview.At(0, 0).RGBA()
			black, _, _, _ := preview.At(31, 0).RGBA()
			if white < 0xf000 || black > 0x1000 {
				t.Fatal("transparent background needs to be white for black text in JPEG previews")
			}
		}
	}
}

func TestVoucherResolutionAndPhotoScaling(t *testing.T) {
	data := pngData(t, image.NewGray(image.Rect(0, 0, 3200, 400)))
	for _, photo := range []bool{false, true} {
		f, err := Process(t.Context(), data, "", photo)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = object.Pack(f); err != nil {
			t.Fatal(err)
		}
		if photo {
			jpegImage(t, f.Content, 2400, 300)
		} else {
			img, decErr := png.Decode(bytes.NewReader(f.Content))
			if decErr != nil || img.Bounds() != image.Rect(0, 0, 3200, 400) {
				t.Fatalf("lost voucher resolution, error %v", decErr)
			}
		}
		jpegImage(t, f.Thumb, 384, 48)
		jpegImage(t, f.Pages[0], 1600, 200)
	}
}

func TestGIFSingleFrameAndCanvas(t *testing.T) {
	src := image.NewPaletted(image.Rect(4, 2, 8, 6), color.Palette{color.Black, color.White})
	data := func(frames int) []byte {
		g := gif.GIF{Config: image.Config{ColorModel: src.Palette, Width: 16, Height: 8}}
		for range frames {
			g.Image = append(g.Image, src)
			g.Delay = append(g.Delay, 10)
		}
		var buf bytes.Buffer
		if err := gif.EncodeAll(&buf, &g); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	single := data(1)
	f, err := Process(t.Context(), single, "image/gif", false)
	if err != nil || f.MIME != "image/png" || len(f.Pages) != 1 {
		t.Fatalf("bad single GIF conversion, error %v", err)
	}
	img, err := png.Decode(bytes.NewReader(f.Content))
	if err != nil || img.Bounds() != image.Rect(0, 0, 16, 8) {
		t.Fatalf("lost logical GIF canvas, error %v", err)
	}
	_, _, _, outside := img.At(0, 0).RGBA()
	_, _, _, inside := img.At(4, 2).RGBA()
	if outside != 0 || inside != 0xffff {
		t.Fatal("wrong GIF frame placement")
	}
	requireInvalid(t, data(2), "image/gif", false, "file")
	requireInvalid(t, single[:len(single)-1], "image/gif", false, "file")
}

func TestGIFCommentsBeforeTrailer(t *testing.T) {
	var buf bytes.Buffer
	if err := gif.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 4)), nil); err != nil {
		t.Fatal(err)
	}
	withComment := append(bytes.Clone(buf.Bytes()[:buf.Len()-1]), []byte("!\xfe\x04data\x00;")...)
	f, err := Process(t.Context(), withComment, "image/gif", false)
	if err != nil || bytes.Contains(f.Content, []byte("data")) {
		t.Fatalf("GIF comment was not removed, error %v", err)
	}
	requireInvalid(t, bytes.Replace(withComment, []byte("\x04data"), []byte("\x06data"), 1), "image/gif", false, "file")
}

func fixtureLength(t *testing.T, size int) uint32 {
	t.Helper()
	if size >= 0 && size <= 65535 {
		return uint32(size)
	}
	t.Fatal("unexpected size for small test fixture")
	return 0
}

func pngChunk(t *testing.T, data []byte, typ string, chunk []byte) []byte {
	t.Helper()
	out := binary.BigEndian.AppendUint32(bytes.Clone(data[:33]), fixtureLength(t, len(chunk)))
	out = append(out, typ...)
	out = append(out, chunk...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[37:]))
	return append(out, data[33:]...)
}

func TestPNGAnimationRejected(t *testing.T) {
	data := pngData(t, image.NewGray(image.Rect(0, 0, 8, 4)))
	if _, err := Process(t.Context(), data, "", true); err != nil {
		t.Fatal(err)
	}
	acTL := []byte{0, 0, 0, 2, 0, 0, 0, 0}
	requireInvalid(t, pngChunk(t, data, "acTL", acTL), "", true, "file")
}

// Two red pixels encoded losslessly with cwebp.
func redWebP(t *testing.T) []byte {
	t.Helper()
	data, err := hex.DecodeString("524946461c000000574542505650384c0f0000002f010000000710fd8ffe0722a2ff0100")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func extendedWebP(t *testing.T, flags byte, trailing []byte) []byte {
	t.Helper()
	src := redWebP(t)
	data := append(bytes.Clone(src[:12]), []byte("VP8X\x0a\x00\x00\x00")...)
	data = append(data, flags, 0, 0, 0, 1, 0, 0, 0, 0, 0)
	data = append(data, src[12:]...)
	data = append(data, trailing...)
	binary.LittleEndian.PutUint32(data[4:], fixtureLength(t, len(data)-8))
	return data
}

func TestWebPStaticOnly(t *testing.T) {
	for _, data := range [][]byte{redWebP(t), extendedWebP(t, 0, nil)} {
		f, err := Process(t.Context(), data, "image/webp", false)
		if err != nil || f.MIME != "image/jpeg" || len(f.Pages) != 1 {
			t.Fatalf("bad WebP conversion, error %v", err)
		}
		img := jpegImage(t, f.Content, 2, 1)
		if r, g, b, _ := img.At(1, 0).RGBA(); r < 0xf000 || g > 0x1000 || b > 0x1000 {
			t.Fatal("expected a red image")
		}
	}
	requireInvalid(t, extendedWebP(t, 2, nil), "", false, "file")
	for _, name := range []string{"ANIM", "ANMF"} {
		requireInvalid(t, extendedWebP(t, 0, []byte(name+"\x00\x00\x00\x00")), "", false, "file")
	}
	requireInvalid(t, extendedWebP(t, 0, redWebP(t)[12:]), "", false, "file")
	requireInvalid(t, extendedWebP(t, 0, []byte("EXIF\xff\xff\xff\xff")), "", false, "file")
}

func TestThinStrokesSurviveDownsampling(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 64, 64))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	// An isolated stroke along the left edge of each eight-pixel column.
	for x := 0; x < 64; x += 8 {
		draw.Draw(img, image.Rect(x, 0, x+1, 64), image.Black, image.Point{}, draw.Src)
	}
	reduced := shrink(img, 8)
	for x := range 8 {
		gray, _, _, _ := reduced.At(x, 0).RGBA()
		if gray < 0xd000 || gray > 0xe800 {
			t.Fatalf("stroke lost or too dark in column %d, brightness %d", x, gray)
		}
	}
}
