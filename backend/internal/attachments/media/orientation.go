package media

import (
	"bytes"
	"encoding/binary"
	"image"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// Only the inline, single SHORT orientation in IFD0 is needed. Never
// follow pointers to GPS, thumbnails, or other EXIF data. Missing or
// malformed metadata leaves pixels upright, just like a missing tag.
func exifOrientation(data []byte) int {
	data = bytes.TrimPrefix(data, []byte("Exif\x00\x00"))
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := int(order.Uint32(data[4:8]))
	if offset < 8 || offset > len(data)-2 {
		return 1
	}
	count := int(order.Uint16(data[offset:]))
	data = data[offset+2:]
	for ; count > 0 && len(data) >= 12; count-- {
		if order.Uint16(data) == 0x0112 && order.Uint16(data[2:]) == 3 && order.Uint32(data[4:]) == 1 {
			if value := int(order.Uint16(data[8:])); value >= 1 && value <= 8 {
				return value
			}
		}
		data = data[12:]
	}
	return 1
}

func jpegOrientation(data []byte) int {
	// Skip the SOI and walk marker lengths up to the first scan.
	for data = data[2:]; len(data) >= 4 && data[0] == 0xff; {
		if data[1] == 0xff {
			data = data[1:]
			continue
		}
		n := int(binary.BigEndian.Uint16(data[2:]))
		if data[1] == 0xda || data[1] == 0xd9 || n < 2 || n > len(data)-2 {
			break
		}
		if data[1] == 0xe1 && bytes.HasPrefix(data[4:n+2], []byte("Exif\x00\x00")) {
			return exifOrientation(data[4 : n+2])
		}
		data = data[n+2:]
	}
	return 1
}

// PNG and WebP decoders can quietly return only the first frame. Reject
// animation markers while walking the chunks, returning zero on failure.
func pngOrientation(data []byte) int {
	orientation := 1
	for data = data[8:]; len(data) >= 12; {
		n := int(binary.BigEndian.Uint32(data))
		if n < 0 || n > len(data)-12 {
			return 0
		}
		switch string(data[4:8]) {
		case "acTL", "fcTL", "fdAT":
			return 0
		case "eXIf":
			orientation = exifOrientation(data[8 : 8+n])
		case "IEND":
			return orientation
		}
		data = data[12+n:]
	}
	return 0
}

func webpOrientation(data []byte) int {
	size := int(binary.LittleEndian.Uint32(data[4:8]))
	if size < 4 || size > len(data)-8 {
		return 0
	}
	orientation, frames := 1, 0
	for data = data[12 : 8+size]; len(data) > 0; {
		if len(data) < 8 {
			return 0
		}
		n := int(binary.LittleEndian.Uint32(data[4:8]))
		if n < 0 || n > len(data)-8-n%2 {
			return 0
		}
		switch string(data[:4]) {
		case "VP8X":
			if n != 10 || data[8]&2 != 0 {
				return 0
			}
		case "ANIM", "ANMF":
			return 0
		case "VP8 ", "VP8L":
			frames++
		case "EXIF":
			orientation = exifOrientation(data[8 : 8+n])
		}
		data = data[8+n+n%2:]
	}
	if frames != 1 {
		return 0
	}
	return orientation
}

func orient(src image.Image, tag int) image.Image {
	if tag == 1 {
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
