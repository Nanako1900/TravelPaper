// Package imagebudget bounds image decoding for both attachments and albums.
package imagebudget

import (
	"errors"
	"image"
	"image/color"
	"io"
)

// Bytes bounds the estimated codec working set for one original. It is
// separate from the process memory limit and the upload byte limit.
const (
	Bytes        = 192 << 20
	MaxEdge      = 16384
	CameraPixels = 32_000_000
	maxPixels    = 50_000_000
)

// ErrExceeded distinguishes a costly but recognizable frame from a bad header.
var ErrExceeded = errors.New("image exceeds decode budget")

var decoder = make(chan struct{}, 1)

// DecoderSlot is shared by all original image workers in this process.
// Keep it until the last use of the decoded raster, including re-encoding.
func DecoderSlot() chan struct{} { return decoder }

// Fits checks the edge limits before multiplying untrusted dimensions.
func Fits(w, h, limit int) bool {
	return w > 0 && h > 0 && w <= MaxEdge && h <= MaxEdge && w*h <= min(limit, maxPixels)
}

// Deep reports whether a decoded sample needs more than one byte.
func Deep(model color.Model) bool {
	return model == color.RGBA64Model || model == color.NRGBA64Model || model == color.Gray16Model || model == color.Alpha16Model
}

// FrameLimit estimates the pixel limit for the formats both pipelines accept.
// Count the codec's working copies as well as its output.
func FrameLimit(typ string, model color.Model) int {
	switch typ {
	case "image/jpeg":
		return CameraPixels // Check also accounts for sampling and coefficients.
	case "image/png":
		if Deep(model) {
			return Bytes / 8
		}
		return min(maxPixels, Bytes/4)
	case "image/gif":
		return Bytes / 5
	case "image/webp":
		return Bytes / 12
	default:
		return 0
	}
}

// Check applies the format's pixel limit and the coding details that
// DecodeConfig omits. It must run before decoding any pixel data.
func Check(r io.ReaderAt, typ string, cfg image.Config, limit int) error {
	if !Fits(cfg.Width, cfg.Height, limit) {
		return ErrExceeded
	}
	switch typ {
	case "image/jpeg":
		n, err := jpegFrameBytes(r, cfg)
		if err != nil {
			return err
		}
		if n > Bytes {
			return ErrExceeded
		}
	case "image/png":
		// Adam7 allocates pass images alongside the final raster. The
		// interlace method is the last byte of the validated IHDR.
		var interlace [1]byte
		if _, err := r.ReadAt(interlace[:], 28); err != nil {
			return err
		}
		if interlace[0] != 0 && cfg.Width*cfg.Height > limit/2 {
			return ErrExceeded
		}
	}
	return nil
}
