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
		switch string(h[4:8]) {
		case "ftyp", "meta", "moov":
			left -= next - off
			if left < 0 {
				return info, false
			}
			if string(h[4:8]) == "meta" {
				if info.lengths != nil || next-off < 4 {
					return info, false
				}
				data := make([]byte, next-off-4)
				if _, err := r.ReadAt(data, off+4); err != nil {
					return info, false
				}
				if !info.parseMeta(data, r.Size()) {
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
		if !visit(string(data[4:8]), data[8:size]) {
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
			if h.lengths != nil {
				return false
			}
			return h.locations(data, fileSize)
		case "iinf":
			if len(data) < 6 {
				return false
			}
			n := 6
			if data[0] != 0 {
				n = 8
			}
			if len(data) < n {
				return false
			}
			return heifBoxes(data[n:], h.itemInfo)
		case "pitm":
			if len(data) < 6 {
				return false
			}
			if data[0] == 0 {
				primary = uint32(binary.BigEndian.Uint16(data[4:]))
			} else if len(data) >= 8 {
				primary = binary.BigEndian.Uint32(data[4:])
			} else {
				return false
			}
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
	id, typ := uint64(binary.BigEndian.Uint16(item[4:])), string(item[8:12])
	if item[0] > 2 {
		if len(item) < 14 {
			return false
		}
		id, typ = uint64(binary.BigEndian.Uint32(item[4:])), string(item[10:14])
	}
	switch typ {
	case "Exif":
		h.exif = append(h.exif, id)
	case "hvc1", "hvc2":
		h.coded = append(h.coded, id)
	}
	return len(h.exif)+len(h.coded) <= maxHEIFEntries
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
	data = data[6:]
	truncated := false
	read := func(n int) uint64 {
		if len(data) < n {
			truncated = true
			return 0
		}
		var v uint64
		for _, x := range data[:n] {
			v = v<<8 | uint64(x)
		}
		data = data[n:]
		return v
	}
	key := 2
	if version == 2 {
		key = 4
	}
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
		if n > remaining || truncated {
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
			if truncated || span > maxHEIFItem-h.lengths[id] || span > uint64(fileSize) {
				return false
			}
			h.lengths[id] += span
			h.total += span
			if h.total > 2*maxHEIFItem {
				return false
			}
		}
	}
	return !truncated
}

func (h heifLayout) canReadExif() bool {
	if len(h.exif) == 0 {
		return false
	}
	for _, id := range h.exif {
		if h.lengths[id] == 0 || h.lengths[id] > maxHEIFHeader {
			return false
		}
	}
	return true
}
