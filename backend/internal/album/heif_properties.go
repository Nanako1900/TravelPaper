package album

import "encoding/binary"

// ipma maps item IDs to one-based property indices. Both widths vary
// independently. The high bit of each index marks an essential property.
func heifAssociations(data []byte, visit func(uint32, uint16)) bool {
	if len(data) < 8 {
		return false
	}
	idBytes, propBytes := 2, 1
	if data[0] != 0 {
		idBytes = 4
	}
	if data[3]&1 != 0 {
		propBytes = 2
	}
	entries := binary.BigEndian.Uint32(data[4:])
	if entries > maxHEIFEntries {
		return false
	}
	data = data[8:]
	for range entries {
		if len(data) < idBytes+1 {
			return false
		}
		id := uint32(binary.BigEndian.Uint16(data))
		if idBytes == 4 {
			id = binary.BigEndian.Uint32(data)
		}
		n := int(data[idBytes]) * propBytes
		data = data[idBytes+1:]
		if len(data) < n {
			return false
		}
		for i := 0; i < n; i += propBytes {
			idx := uint16(data[i] & 0x7f)
			if propBytes == 2 {
				idx = binary.BigEndian.Uint16(data[i:]) & 0x7fff
			}
			if idx != 0 {
				visit(id, idx)
			}
		}
		data = data[n:]
	}
	return true
}

func (h *heifLayout) properties(data []byte, primary uint32) bool {
	chosen := make(map[uint16]bool)
	var container []byte
	if !heifBoxes(data, func(kind string, b []byte) bool {
		switch kind {
		case "ipma":
			if len(h.associations) >= maxHEIFEntries {
				return false
			}
			h.associations = append(h.associations, b)
			return heifAssociations(b, func(id uint32, idx uint16) {
				if primary != 0 && primary == id {
					chosen[idx] = true
				}
			})
		case "ipco":
			if container != nil {
				return false
			}
			container = b
		}
		return true
	}) {
		return false
	}
	var index uint16
	angle, mirror := -1, -1
	ok := heifBoxes(container, func(kind string, v []byte) bool {
		index++
		if index > maxHEIFEntries {
			return false
		}
		switch kind {
		// The primary item may be a grid. Count deep tiles even when
		// their depth properties aren't attached to the grid itself.
		case "hvcC":
			if h.configs == nil {
				h.configs = make(map[uint16][]byte)
			}
			h.configs[index] = v
			h.deep = h.deep || len(v) < 19 || v[17]&7 > 0 || v[18]&7 > 0
		case "pixi":
			if len(v) < 5 || len(v)-5 < int(v[4]) {
				return false
			}
			for _, bits := range v[5:] {
				h.deep = h.deep || bits > 8
			}
		case "irot", "imir":
			if !chosen[index] {
				return true
			}
			if len(v) < 1 {
				return false
			}
			if kind == "irot" {
				angle = int(v[0] & 3)
			} else {
				mirror = int(v[0] & 1)
			}
		}
		return true
	})
	if ok && (angle >= 0 || mirror >= 0) {
		// HEIF rotates by counter-clockwise quarter turns, then mirrors.
		// Tag 1 is an explicit identity and suppresses EXIF rotation.
		tags := [3][4]int{{1, 8, 3, 6}, {4, 5, 2, 7}, {2, 7, 4, 5}}
		h.orientation = tags[mirror+1][max(0, angle)]
	}
	return ok
}
