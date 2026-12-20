package album

import (
	"errors"
	"image/color"
)

// ErrDecodeBudget is a permanent outcome for this original. Retrying the
// same decoder cannot make the image smaller. A client JPEG can still work.
var ErrDecodeBudget = errors.New("album image exceeds decode budget")

const (
	decodeBytes  = 192 << 20
	maxEdge      = 16384
	maxPixels    = 50_000_000
	cameraPixels = 32_000_000
	tiffPixels   = 4_000_000
)

func safeSize(w, h int) bool {
	return w > 0 && h > 0 && w <= maxEdge && h <= maxEdge && w*h <= maxPixels
}

func validAspect(w, h int) bool {
	return max(w, h) <= 20*min(w, h)
}

// Until PUT we have no SOF, interlace or bit-depth information. Use the
// ordinary 8-bit limit, reserving the advertised bytes for HEIF payloads.
func needsPreview(p Photo, typ string) bool {
	var layout heifLayout
	switch typ {
	case "image/heic", "image/heif":
		if p.Size < 0 || p.Size > 2*maxHEIFItem {
			return true
		}
		layout.total = uint64(p.Size)
	case "image/jpeg", "image/png", "image/gif", "image/tiff", "image/webp":
	default:
		return true
	}
	limit := frameLimit(typ, color.NRGBAModel, layout, p.Size)
	return limit == 0 || p.Width != nil && p.Height != nil && (*p.Width)*(*p.Height) > limit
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
		// Decode checks actual SOF sampling and coefficient storage as well.
		limit = cameraPixels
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
		// Native 8-bit 4:2:0 planes use 1.5 bytes/pixel. Leave room for
		// tile buffers, a combined grid and alpha. Only previews rotate.
		limit = cameraPixels
		cost = 6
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
