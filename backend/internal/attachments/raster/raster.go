// Package raster shares pixel and TIFF primitives across the two image
// pipelines. It does not register decoders or follow metadata pointers.
package raster

import (
	"encoding/binary"
	"image"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// TIFFHeader reads the byte order and the offset of the first directory.
func TIFFHeader(data []byte) (binary.ByteOrder, int64) {
	if len(data) < 8 {
		return nil, 0
	}
	switch string(data[:4]) {
	case "II*\x00":
		return binary.LittleEndian, int64(binary.LittleEndian.Uint32(data[4:]))
	case "MM\x00*":
		return binary.BigEndian, int64(binary.BigEndian.Uint32(data[4:]))
	}
	return nil, 0
}

// Orientation returns zero for an invalid or missing inline SHORT tag.
func Orientation(b binary.ByteOrder, entry []byte) int {
	if b == nil || len(entry) < 12 || b.Uint16(entry) != 0x112 || b.Uint16(entry[2:]) != 3 || b.Uint32(entry[4:]) != 1 {
		return 0
	}
	if v := int(b.Uint16(entry[8:])); v >= 1 && v <= 8 {
		return v
	}
	return 0
}

// Fit scales down to the requested edge, rounding the short side to at least one pixel.
func Fit(size image.Point, edge int) image.Point {
	long := max(size.X, size.Y)
	if long <= edge {
		return size
	}
	scale := func(n int) int { return max(1, (n*edge+long/2)/long) }
	return image.Pt(scale(size.X), scale(size.Y))
}

// Orient applies an EXIF transform to a decoded, zero-origin image.
func Orient(src image.Image, tag int) image.Image {
	if tag < 2 || tag > 8 {
		return src
	}
	b := src.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	transforms := [...]f64.Aff3{
		2: {-1, 0, w, 0, 1, 0},
		3: {-1, 0, w, 0, -1, h},
		4: {1, 0, 0, 0, -1, h},
		5: {0, 1, 0, 1, 0, 0},
		6: {0, -1, h, 1, 0, 0},
		7: {0, -1, h, -1, 0, w},
		8: {0, 1, 0, -1, 0, w},
	}
	dstBounds := b
	if tag >= 5 {
		dstBounds = image.Rect(0, 0, b.Dy(), b.Dx())
	}
	dst := image.NewRGBA(dstBounds)
	draw.NearestNeighbor.Transform(dst, transforms[tag], src, b, draw.Src, nil)
	return dst
}
