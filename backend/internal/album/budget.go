package album

import (
	"errors"
	"image/color"

	"github.com/Nanako1900/TravelPaper/backend/internal/imagebudget"
)

// ErrDecodeBudget is a permanent outcome for this original. Retrying the
// same decoder cannot make the image smaller. A client JPEG can still work.
var ErrDecodeBudget = imagebudget.ErrExceeded

// PermanentPreviewError reports original-image failures that cannot be
// resolved by trying the same decoder again. A later client JPEG can help.
func PermanentPreviewError(err error) bool {
	return errors.Is(err, ErrDecodeBudget) || errors.Is(err, ErrUnsupportedMatrix)
}

const (
	decodeBytes = imagebudget.Bytes
	maxEdge     = imagebudget.MaxEdge
	tiffPixels  = 4_000_000
)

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
	deep := extra.deep || imagebudget.Deep(model)
	var cost, limit int
	available := int64(decodeBytes)
	switch typ {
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
		limit = imagebudget.CameraPixels
		cost = 6
		if deep {
			cost = 28
		}
		if extra.total > 2*maxHEIFItem {
			return 0
		}
		available -= int64(extra.total) + maxHEIFHeader
	default:
		return imagebudget.FrameLimit(typ, model)
	}
	return min(limit, int(max(0, available)/int64(cost)))
}
