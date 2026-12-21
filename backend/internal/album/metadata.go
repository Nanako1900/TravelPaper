package album

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gen2brain/h265/heic"
)

// Read only the TIFF directory entries needed for capture time, orientation
// and DNG classification. Never dereference GPS, thumbnail or maker-note IFDs.
type metadata struct {
	orientation                      int
	dng                              bool
	original, modified, offset, zone string
}

func (m metadata) taken(loc *time.Location) *time.Time {
	for _, pair := range [][2]string{{m.original, m.offset}, {m.modified, m.zone}} {
		layout := "2006:01:02 15:04:05"
		t, err := time.ParseInLocation(layout, pair[0], loc)
		if err != nil {
			continue
		}
		if z, e := time.Parse(layout+"Z07:00", pair[0]+pair[1]); e == nil {
			t = z
		}
		t = t.UTC()
		if t.Year() > 0 && t.Year() <= 9999 {
			return &t
		}
	}
	return nil
}

func inspectTIFF(r io.ReaderAt) metadata {
	m := metadata{orientation: 1}
	var header [8]byte
	if _, err := r.ReadAt(header[:], 0); err != nil {
		return m
	}
	var order binary.ByteOrder
	switch string(header[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return m
	}
	first := int64(order.Uint32(header[4:]))
	next := m.directory(r, order, first)
	if next > 0 && next != first {
		m.directory(r, order, next)
	}
	return m
}

func (m *metadata) directory(r io.ReaderAt, b binary.ByteOrder, off int64) int64 {
	var n [2]byte
	if off < 8 {
		return 0
	}
	if _, err := r.ReadAt(n[:], off); err != nil {
		return 0
	}
	count := int(b.Uint16(n[:]))
	if count > 1024 {
		return 0
	}
	entries := make([]byte, count*12)
	if _, err := r.ReadAt(entries, off+2); err != nil {
		return 0
	}
	var next int64
	for len(entries) >= 12 {
		e := entries[:12]
		entries = entries[12:]
		typ, size := b.Uint16(e[2:]), b.Uint32(e[4:])
		switch tag := b.Uint16(e); tag {
		case 0x112:
			if v := int(b.Uint16(e[8:])); typ == 3 && size == 1 && v >= 1 && v <= 8 {
				m.orientation = v
			}
		case 0x8769:
			if typ == 4 && size == 1 {
				next = int64(b.Uint32(e[8:]))
			}
		case 0xc612:
			m.dng = true
		case 0x132, 0x9003, 0x9010, 0x9011:
			if typ != 2 || size < 5 || size > 32 {
				continue
			}
			val := make([]byte, size)
			if _, err := r.ReadAt(val, int64(b.Uint32(e[8:]))); err != nil {
				continue
			}
			text := strings.TrimRight(string(val), "\x00 ")
			switch tag {
			case 0x132:
				m.modified = text
			case 0x9003:
				m.original = text
			case 0x9010:
				m.zone = text
			case 0x9011:
				m.offset = text
			}
		}
	}
	return next
}

func videoBrand(brand string) bool {
	switch brand {
	case "qt  ", "isom", "mp41", "mp42", "M4V ", "avc1", "3gp4", "3gp5", "iso2", "iso6", "MSNV", "M4VH", "M4VP":
		return true
	}
	return false
}

func sniff(b []byte) (string, bool) {
	if len(b) >= 12 && string(b[4:8]) == "ftyp" {
		if videoBrand(string(b[8:12])) {
			return "", true
		}
		end := min(len(b), int(binary.BigEndian.Uint32(b)))
		for i := 8; i+4 <= end; i += 4 {
			if i == 12 {
				continue
			}
			switch string(b[i : i+4]) {
			case "heic", "heix", "hevc", "hevx":
				return "image/heic", false
			case "avif", "avis":
				return "application/octet-stream", false
			}
		}
		switch string(b[8:12]) {
		case "mif1", "msf1", "heif":
			return "image/heif", false
		}
	}
	if len(b) >= 4 && (string(b[:4]) == "II*\x00" || string(b[:4]) == "MM\x00*") {
		return "image/tiff", false
	}
	typ := http.DetectContentType(b)
	switch typ {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return typ, false
	}
	video := strings.HasPrefix(typ, "video/") || bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3})
	return "application/octet-stream", video
}

func inspect(r *io.SectionReader, mime string) (meta metadata) {
	meta.orientation = 1
	// Corrupt metadata must never prevent retrieval of the original.
	defer func() {
		if recover() != nil {
			meta = metadata{orientation: 1}
		}
	}()
	switch mime {
	case "image/tiff", "image/x-adobe-dng":
		return inspectTIFF(r)
	case "image/heic", "image/heif":
		if layout, ok := heifHeader(r); ok && layout.canReadExif() {
			if raw, err := heic.RawExif(r); err == nil {
				return inspectTIFF(bytes.NewReader(raw))
			}
		}
	case "image/jpeg", "image/webp", "image/png":
		if tags := exifBlock(r, mime); tags != nil {
			return inspectTIFF(tags)
		}
	}
	return meta
}

func exifBlock(r *io.SectionReader, mime string) io.ReaderAt {
	off := map[string]int64{"image/jpeg": 2, "image/png": 8, "image/webp": 12}[mime]
	var buf [8]byte
	for range 256 {
		if _, err := r.ReadAt(buf[:], off); err != nil {
			return nil
		}
		var n, start int64
		var match bool
		switch mime {
		case "image/jpeg":
			if buf[0] != 0xff || buf[1] == 0xda || buf[1] == 0xd9 {
				return nil
			}
			if buf[1] == 0xff {
				off++
				continue
			}
			n = int64(binary.BigEndian.Uint16(buf[2:])) - 2
			start = off + 4
			off = start + n
			match = buf[1] == 0xe1
		case "image/png":
			n = int64(binary.BigEndian.Uint32(buf[:]))
			start = off + 8
			off = start + n + 4
			match = string(buf[4:]) == "eXIf"
		case "image/webp":
			n = int64(binary.LittleEndian.Uint32(buf[4:]))
			start = off + 8
			off = start + n + n%2
			match = string(buf[:4]) == "EXIF"
		}
		if n < 0 || off > r.Size() {
			return nil
		}
		if !match || n < 8 {
			continue
		}
		if _, err := r.ReadAt(buf[:6], start); err != nil {
			return nil
		}
		if string(buf[:6]) == "Exif\x00\x00" {
			start += 6
			n -= 6
		} else if mime == "image/jpeg" {
			continue
		}
		return io.NewSectionReader(r, start, n)
	}
	return nil
}
