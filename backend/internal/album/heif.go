package album

import (
	"encoding/binary"
	"io"
	"math"
)

// The HEIF reader allocates each requested box and concatenates the extents
// of an item. Bound both independently of the decoded pixel limit. A file may
// contain a large mdat box; the preflight seeks past it without reading it.
const (
	maxHEIFHeader  = 4 << 20
	maxHEIFItem    = 64 << 20
	maxHEIFEntries = 4096
)

// Keep file ranges, not the compressed samples. Metadata inspection at
// completion never opens them. The preview worker checks their SPS later.
type heifExtent struct{ off, size uint64 }
type heifItem struct {
	method uint64
	spans  []heifExtent
}

type heifLayout struct {
	items        map[uint64]*heifItem
	coded        []uint64
	idat         []byte
	configs      map[uint16][]byte
	associations [][]byte
	lengths      map[uint64]uint64
	total        uint64
	exif         []uint64
	orientation  int
	deep         bool
	hasMoov      bool
}

func heifHeader(r *io.SectionReader) (heifLayout, bool) {
	var info heifLayout
	left := int64(maxHEIFHeader)
	off := int64(0)
	for range 256 {
		if off == r.Size() {
			return info, len(info.lengths) > 0
		}
		var h [16]byte
		if _, err := r.ReadAt(h[:8], off); err != nil {
			return info, false
		}
		size := int64(binary.BigEndian.Uint32(h[:]))
		header := int64(8)
		switch size {
		case 0:
			size = r.Size() - off
		case 1:
			if _, err := r.ReadAt(h[8:], off+8); err != nil {
				return info, false
			}
			large := binary.BigEndian.Uint64(h[8:])
			if large > math.MaxInt64 {
				return info, false
			}
			size = int64(large)
			header = 16
		}
		if size < header || size > r.Size()-off {
			return info, false
		}
		next := off + size
		off += header
		switch kind := string(h[4:8]); kind {
		case "ftyp", "meta", "moov":
			left -= next - off
			if left < 0 {
				return info, false
			}
			if kind == "moov" {
				info.hasMoov = true
			}
			if kind == "meta" {
				if info.lengths != nil || next-off < 4 {
					return info, false
				}
				data := make([]byte, next-off-4)
				if _, err := r.ReadAt(data, off+4); err != nil || !info.parseMeta(data, r.Size()) {
					return info, false
				}
			}
		}
		off = next
	}
	return info, false
}

// Nested metadata boxes are small enough to fit their 32-bit length.
func heifBoxes(data []byte, visit func(string, []byte) bool) bool {
	for len(data) > 0 {
		if len(data) < 8 {
			return false
		}
		size := binary.BigEndian.Uint32(data)
		if size < 8 || int64(size) > int64(len(data)) {
			return false
		}
		// Skip these as h265 does. They don't take up a property index.
		if kind := string(data[4:8]); kind != "uuid" && !visit(kind, data[8:size]) {
			return false
		}
		data = data[size:]
	}
	return true
}

func (h *heifLayout) parseMeta(b []byte, fileSize int64) bool {
	var primary uint32
	var properties []byte
	ok := heifBoxes(b, func(kind string, data []byte) bool {
		switch kind {
		case "idat":
			h.idat = data
		case "iloc":
			return h.lengths == nil && h.locations(data, fileSize)
		case "iinf", "pitm":
			if len(data) < 6 {
				return false
			}
			fields := data[4:]
			value := readField[uint32](&fields, idWidth(data[0] != 0))
			if fields == nil {
				return false
			}
			if kind == "iinf" {
				return heifBoxes(fields, h.itemInfo)
			}
			primary = value
		case "iprp":
			if properties != nil {
				return false
			}
			properties = data
		}
		return true
	})
	// pitm may follow iprp. Only the primary item's transforms apply.
	return ok && h.properties(properties, primary)
}

func (h *heifLayout) itemInfo(kind string, item []byte) bool {
	if kind != "infe" || len(item) < 12 || item[0] < 2 {
		return true
	}
	fields := item[4:]
	id := readField[uint64](&fields, idWidth(item[0] > 2))
	if len(fields) < 6 {
		return false
	}
	switch string(fields[2:6]) {
	case "Exif":
		h.exif = append(h.exif, id)
	case "hvc1", "hvc2":
		h.coded = append(h.coded, id)
	}
	return len(h.exif)+len(h.coded) <= maxHEIFEntries
}

// A short read invalidates the rest of the box. A non-nil, empty slice
// marks a successful read ending exactly at the box boundary.
func readField[T uint16 | uint32 | uint64](f *[]byte, n int) T {
	if len(*f) < n {
		*f = nil
		return 0
	}
	var v T
	for _, x := range (*f)[:n] {
		v = v<<8 | T(x)
	}
	*f = (*f)[n:]
	return v
}

func idWidth(wide bool) int {
	if wide {
		return 4
	}
	return 2
}

// iloc versions 0, 1 and 2 use variable-width, big-endian integers.
func (h *heifLayout) locations(data []byte, fileSize int64) bool {
	if len(data) < 8 || data[0] > 2 || fileSize <= 0 {
		return false
	}
	version := data[0]
	offset, length, base, index := int(data[4]>>4), int(data[4]&15), int(data[5]>>4), int(data[5]&15)
	if version == 0 {
		index = 0
	}
	for _, width := range []int{offset, length, base, index} {
		if width != 0 && width != 4 && width != 8 {
			return false
		}
	}
	fields := data[6:]
	read := func(n int) uint64 { return readField[uint64](&fields, n) }
	key := idWidth(version == 2)
	count := read(key)
	if count == 0 || count > maxHEIFEntries {
		return false
	}
	h.lengths = make(map[uint64]uint64)
	h.items = make(map[uint64]*heifItem)
	remaining := uint64(maxHEIFEntries)
	for range count {
		id := read(key)
		if h.items[id] != nil {
			return false
		}
		item := new(heifItem)
		h.items[id] = item
		if version >= 1 {
			item.method = read(2) & 15
		}
		read(2)
		start := read(base)
		n := read(2)
		if n > remaining || fields == nil {
			return false
		}
		remaining -= n
		for range n {
			read(index)
			off := read(offset)
			if start > uint64(fileSize) || off > uint64(fileSize)-start {
				return false
			}
			span := read(length)
			item.spans = append(item.spans, heifExtent{start + off, span})
			if span == 0 {
				span = uint64(fileSize)
			}
			if fields == nil || span > maxHEIFItem-h.lengths[id] || span > uint64(fileSize) {
				return false
			}
			h.lengths[id] += span
			h.total += span
			if h.total > 2*maxHEIFItem {
				return false
			}
		}
	}
	return true
}

func (h heifLayout) canReadExif() bool {
	for _, id := range h.exif {
		if h.lengths[id] == 0 || h.lengths[id] > maxHEIFHeader {
			return false
		}
	}
	return len(h.exif) > 0
}
