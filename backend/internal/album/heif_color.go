package album

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/gen2brain/h265/heic"
)

// ErrUnsupportedMatrix identifies a color conversion we cannot perform on
// this HEIC. Other decoder and storage failures keep their own retry policy.
var ErrUnsupportedMatrix = fmt.Errorf("unsupported heic color matrix: %w", heic.ErrUnsupported)

func heifImage(r io.Reader, limit int) (image.Image, error) {
	img, ci, err := heic.DecodeColor(r, heic.Options{ToYCbCr: true, Threads: 1, FrameSizeLimit: limit, MaxFrames: 1})
	if err != nil {
		// For deep frames h265 converts the colors itself and returns the
		// color description on conversion failure. Other unsupported HEIC
		// features can produce the same error without a matrix.
		if errors.Is(err, heic.ErrUnsupported) && unsupportedCodecMatrix(ci) {
			return nil, ErrUnsupportedMatrix
		}
		return nil, err
	}
	return displayPlanes(img, ci)
}

func unsupportedCodecMatrix(ci heic.ColorInfo) bool {
	switch ci.Matrix {
	case 3, 10, 11, 12, 13, 14:
		return true
	case 8:
		return !ci.FullRange // h265 can convert full-range YCgCo.
	default:
		return false
	}
}

// Go's image.YCbCr assumes full-range BT.601. Keep the native planes but
// convert the samples the scaler actually uses when HEIF signals a different
// matrix or video range. No full-resolution RGB or rotated copy is needed.
type heifPlanes struct {
	image.Image
	planes                                 *image.YCbCr
	alpha                                  *image.NYCbCrA
	bias, scale, red, greenU, greenV, blue float64
}

func displayPlanes(img image.Image, ci heic.ColorInfo) (image.Image, error) {
	p := &heifPlanes{Image: img, scale: 1}
	switch v := img.(type) {
	case *image.YCbCr:
		p.planes = v
	case *image.NYCbCrA:
		p.planes = &v.YCbCr
		p.alpha = v
	default:
		return img, nil // Monochrome, or a deep frame already converted by the codec.
	}
	kr, kb := 0.299, 0.114
	switch ci.Matrix {
	case 0:
		if p.planes.SubsampleRatio == image.YCbCrSubsampleRatio444 {
			return nil, ErrUnsupportedMatrix // GBR, not a subsampled YCbCr frame.
		}
	case 1:
		kr, kb = 0.2126, 0.0722
	case 2, 5, 6:
		if ci.FullRange {
			return img, nil
		}
	case 4:
		kr, kb = 0.30, 0.11
	case 7:
		kr, kb = 0.212, 0.087
	case 9:
		kr, kb = 0.2627, 0.0593
	default:
		return nil, ErrUnsupportedMatrix
	}
	uv := 1.0
	if !ci.FullRange {
		p.bias, p.scale, uv = 16, 255.0/219, 255.0/224
	}
	p.red, p.blue = 2*(1-kr)*uv, 2*(1-kb)*uv
	p.greenU, p.greenV = -kb*p.blue/(1-kr-kb), -kr*p.red/(1-kr-kb)
	return p, nil
}

func (p *heifPlanes) ColorModel() color.Model { return color.RGBA64Model }
func (p *heifPlanes) At(x, y int) color.Color { return p.RGBA64At(x, y) }
func (p *heifPlanes) RGBA64At(x, y int) color.RGBA64 {
	if !image.Pt(x, y).In(p.Bounds()) {
		return color.RGBA64{}
	}
	sample := p.planes.YCbCrAt(x, y)
	luma := (float64(sample.Y) - p.bias) * p.scale
	u, v := float64(sample.Cb)-128, float64(sample.Cr)-128
	a := uint16(65535)
	if p.alpha != nil {
		a = uint16(p.alpha.A[p.alpha.AOffset(x, y)]) * 257
	}
	channel := func(v float64) uint16 {
		return uint16(min(255, max(0, v))*float64(a)/255 + 0.5)
	}
	return color.RGBA64{R: channel(luma + p.red*v), G: channel(luma + p.greenU*u + p.greenV*v), B: channel(luma + p.blue*u), A: a}
}
