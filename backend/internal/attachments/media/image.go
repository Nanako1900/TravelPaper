package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/gif"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // Register DecodeConfig and Decode for static WebP.

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/raster"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/imagebudget"
)

func processImage(ctx context.Context, data []byte, actual string, photo bool) (object.File, error) {
	src, orientation, err := decodeImage(data, actual)
	if err != nil {
		return object.File{}, err
	}
	if err = ctx.Err(); err != nil {
		return object.File{}, diagnostic.At("media", "decode image", err)
	}
	if photo {
		src = shrink(src, photoEdge)
	}
	src = raster.Orient(src, orientation)
	// Keep screenshots lossless and preserve alpha. Opaque illustrations
	// are compressed more aggressively than full-resolution vouchers.
	f := object.File{MIME: "image/jpeg"}
	quality := 92
	if (!photo && (actual == "image/png" || actual == "image/gif")) || !opaque(src) {
		f.MIME, quality = "image/png", 0
	} else if photo {
		quality = 84
	}
	content, err := encode(ctx, src, quality, object.MaxFileBytes)
	if err != nil {
		return object.File{}, err
	}
	f.Content = content
	if err = addPreview(ctx, &f, src); err != nil {
		return object.File{}, err
	}
	return f, nil
}

func decodeImage(data []byte, actual string) (image.Image, int, error) {
	// Importing the album decoder registers HEIF with image globally.
	// Keep the ordinary attachment path out of that decoder entirely.
	if actual == "image/heic" || actual == "image/heif" || len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return nil, 0, core.Invalid("file")
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || actual != "image/"+kind || !validSize(cfg.Width, cfg.Height) {
		return nil, 0, core.Invalid("file")
	}
	limit := imagebudget.FrameLimit(actual, cfg.ColorModel)
	if err = imagebudget.Check(bytes.NewReader(data), actual, cfg, limit); err != nil {
		if errors.Is(err, imagebudget.ErrExceeded) {
			return nil, 0, ErrTooLarge
		}
		return nil, 0, core.Invalid("file")
	}
	if kind == "gif" {
		src := singleGIF(data, cfg)
		if src == nil {
			return nil, 0, core.Invalid("file")
		}
		return src, 1, nil
	}
	orientation := 1
	switch kind {
	case "jpeg":
		orientation = jpegOrientation(data)
	case "png":
		orientation = pngOrientation(data)
	case "webp":
		orientation = webpOrientation(data)
	}
	if orientation == 0 {
		return nil, 0, core.Invalid("file")
	}
	src, decodedKind, err := image.Decode(bytes.NewReader(data))
	if err != nil || decodedKind != kind || src.Bounds() != image.Rect(0, 0, cfg.Width, cfg.Height) {
		return nil, 0, core.Invalid("file")
	}
	return src, orientation, nil
}

func validSize(w, h int) bool {
	return imagebudget.Fits(w, h, imagebudget.CameraPixels)
}

func singleGIF(data []byte, cfg image.Config) image.Image {
	// A bytes.Reader implements io.ByteReader, so gif.Decode stops exactly
	// after frame one. DecodeAll would allocate all frames before we can
	// reject an animation.
	r := bytes.NewReader(data)
	src, err := gif.Decode(r)
	if err != nil || src.Bounds().Empty() || !gifTrailer(data[len(data)-r.Len():]) {
		return nil
	}
	canvas := image.Rect(0, 0, cfg.Width, cfg.Height)
	if src.Bounds() == canvas {
		return src
	}
	dst := image.NewNRGBA(canvas)
	draw.Draw(dst, src.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

// Comment and application extensions may follow an image. Skip their
// length-prefixed sub-blocks, then require the trailer, never another frame.
func gifTrailer(data []byte) bool {
	for len(data) >= 2 && data[0] == '!' && (data[1] == 0xfe || data[1] == 0xff) {
		data = data[2:]
		for len(data) > 0 {
			n := int(data[0])
			if n >= len(data) {
				return false
			}
			data = data[n+1:]
			if n == 0 {
				break
			}
		}
	}
	return len(data) > 0 && data[0] == ';'
}
