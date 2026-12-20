package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const (
	thumbEdge = 384
	pageEdge  = 1600
	photoEdge = 2400
)

// Stop expanding a compact input as soon as the stored representation
// would exceed its limit. Both codecs stream their writes through this gate.
type output struct {
	ctx   context.Context
	limit int
	buf   bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	if err := o.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > o.limit-o.buf.Len() {
		return 0, ErrTooLarge
	}
	return o.buf.Write(p)
}

// A quality of zero selects lossless PNG.
func encode(ctx context.Context, src image.Image, quality, limit int) ([]byte, error) {
	out := &output{ctx: ctx, limit: limit}
	var err error
	if quality == 0 {
		err = png.Encode(out, src)
	} else {
		err = jpeg.Encode(out, src, &jpeg.Options{Quality: quality})
	}
	if err != nil {
		return nil, diagnostic.At("media", "encode image", err)
	}
	return out.buf.Bytes(), nil
}

func shrink(src image.Image, edge int) image.Image {
	size := src.Bounds().Size()
	long := max(size.X, size.Y)
	if long <= edge {
		return src
	}
	scale := func(n int) int { return max(1, (n*edge+long/2)/long) }
	// Halve in stages so thin receipt strokes do not fall between sample
	// points. No full source-height resampling buffer is needed.
	resize := func(w, h int) image.Image {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		return dst
	}
	for max(src.Bounds().Dx(), src.Bounds().Dy()) > 2*edge {
		src = resize((src.Bounds().Dx()+1)/2, (src.Bounds().Dy()+1)/2)
	}
	return resize(scale(size.X), scale(size.Y))
}

func opaque(src image.Image) bool {
	img, ok := src.(interface{ Opaque() bool })
	return ok && img.Opaque()
}

func whiteBackground(src image.Image) image.Image {
	if opaque(src) {
		return src
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	return dst
}

// The first page supplies the thumbnail. Pages are encoded one at a time
// so only their bounded JPEG bytes survive the render call.
func addPreview(ctx context.Context, f *object.File, src image.Image) error {
	page := whiteBackground(shrink(src, pageEdge))
	if len(f.Pages) == 0 {
		thumb, err := encode(ctx, shrink(page, thumbEdge), 80, object.MaxThumbBytes)
		if err != nil {
			return err
		}
		f.Thumb = thumb
	}
	left := object.MaxPreviewBytes
	for _, p := range f.Pages {
		left -= len(p)
	}
	data, err := encode(ctx, page, 86, left)
	if errors.Is(err, ErrTooLarge) {
		return core.Invalid("file")
	}
	if err != nil {
		return err
	}
	f.Pages = append(f.Pages, data)
	return nil
}
