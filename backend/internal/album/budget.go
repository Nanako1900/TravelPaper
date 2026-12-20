package album

import (
	"errors"
	"image/color"
)

// ErrDecodeBudget is a permanent outcome for this original. Retrying the
// same decoder cannot make the image smaller. A client JPEG can still work.
var ErrDecodeBudget = errors.New("album image exceeds decode budget")

const (
	decodeBytes = 192 << 20
	maxPixels   = 50_000_000
	tiffPixels  = 4_000_000
)

func safeSize(w, h int) bool {
	return w > 0 && h > 0 && w <= 16384 && h <= 16384 && w*h <= maxPixels
}

// Estimate the decoded surfaces before calling Decode. Include the codec's
// working copies, not just the pixels in the final JPEG. This is a per-job
// estimate, distinct from a process memory limit.
func frameLimit(typ string, model color.Model, extra heifLayout, fileBytes int64) int {
	deep := extra.deep || model == color.RGBA64Model || model == color.NRGBA64Model || model == color.Gray16Model || model == color.Alpha16Model
	cost, limit, available := 4, maxPixels, int64(decodeBytes)
	if deep {
		cost = 8
	}
	switch typ {
	case "image/jpeg":
		// Allow for progressive coefficients and multiple image components.
		cost = 16
	case "image/gif":
		cost = 5
	case "image/webp":
		cost = 12
	case "image/tiff":
		// Strips and decompression buffers may coexist with the decoded raster.
		limit = tiffPixels
		cost = 32
		if deep {
			cost = 40
		}
		available -= fileBytes
	case "image/heic", "image/heif":
		// Coded planes, a combined grid and the possible AutoRotate copy.
		cost = 14
		if deep {
			cost = 28
		}
		if extra.total > 2*maxHEIFItem {
			return 0
		}
		available -= int64(extra.total) + maxHEIFHeader
	}
	return min(limit, int(max(0, available)/int64(cost)))
}
