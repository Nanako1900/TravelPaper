package album

import "image"

// Coded sizes are padded to whole coding blocks of up to 64 samples.
const maxCodedEdge = maxEdge + 63

// spsSize reads the coded size from an SPS payload. It stops there: the
// decoder checks the rest. See 7.3.2.2.1 and 7.3.3 of H.265.
func spsSize(rbsp []byte) (image.Point, bool) {
	r := bitReader{data: rbsp}
	r.skip(4)
	layers := int(r.read(3))
	r.skip(1 + 96) // nesting flag, general profile and level
	var skip int
	if layers > 0 {
		for i := range 8 {
			flags := r.read(2)
			if i < layers {
				skip += int(flags>>1)*88 + int(flags&1)*8
			}
		}
	}
	r.skip(skip)
	r.golomb() // SPS ID
	if r.golomb() == 3 {
		r.skip(1) // separate color planes
	}
	w, h := r.golomb(), r.golomb()
	if r.failed || w == 0 || h == 0 || w > maxCodedEdge || h > maxCodedEdge {
		return image.Point{}, false
	}
	return image.Pt(int(w), int(h)), true
}

type bitReader struct {
	data   []byte
	pos    int
	failed bool
}

func (r *bitReader) skip(n int) {
	r.pos += n
	if r.pos > 8*len(r.data) {
		r.failed = true
	}
}

func (r *bitReader) read(n int) (v uint32) {
	for range n {
		at := r.pos
		if r.skip(1); r.failed {
			return 0
		}
		v = v<<1 | uint32(r.data[at/8]>>(7-at%8)&1)
	}
	return v
}

// golomb reads an unsigned Exp-Golomb code of up to 16 leading zeros, far
// more than any field here needs.
func (r *bitReader) golomb() uint32 {
	zeros := 0
	for r.read(1) == 0 {
		if zeros++; r.failed || zeros > 16 {
			r.failed = true
			return 0
		}
	}
	return 1<<zeros + r.read(zeros) - 1
}
