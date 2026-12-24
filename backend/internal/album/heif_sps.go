package album

import (
	"bytes"
	"encoding/binary"
	"image"
	"io"
	"math"
	"slices"

	"github.com/gen2brain/h265/hevc"
)

// Only the picture decoder reads the item payloads. Check every coded
// item, including grid tiles, against its own hvcC before allocating pixels.
func (h *heifLayout) checkHEVC(r *io.SectionReader) error {
	// If the primary item is missing or unsupported, h265 may decode a
	// moov track even when other items pass. Its SPS is outside these checks.
	if len(h.coded) == 0 || h.hasMoov {
		return ErrDecodeBudget
	}
	configs := make(map[uint16]*checkedHEVC)
	for index, data := range h.configs {
		cfg, err := checkHEVCConfig(data)
		if err != nil {
			return err
		}
		configs[index] = cfg
	}
	byItem := make(map[uint64]*checkedHEVC)
	for _, data := range h.associations {
		// Match the decoder's first associated hvcC, not the grid's
		// configuration or a different item's NAL length size.
		if !heifAssociations(data, func(id uint32, index uint16) {
			key := uint64(id)
			if cfg := configs[index]; cfg != nil && h.items[key] != nil && byItem[key] == nil {
				byItem[key] = cfg
			}
		}) {
			return ErrDecodeBudget
		}
	}
	remaining := maxHEIFEntries
	for _, id := range h.coded {
		cfg, item := byItem[id], h.items[id]
		if cfg == nil || item == nil {
			return ErrDecodeBudget
		}
		data := r
		if item.method == 1 {
			data = io.NewSectionReader(bytes.NewReader(h.idat), 0, int64(len(h.idat)))
		} else if item.method != 0 {
			return ErrDecodeBudget
		}
		sample := heifSample{data: data, spans: slices.Clone(item.spans)}
		if err := cfg.checkSample(&sample, &remaining); err != nil {
			return err
		}
	}
	return checkSizes(configs)
}

// Tiles share one coded size. Thumbnails and auxiliary images add a few
// smaller ones.
func checkSizes(configs map[uint16]*checkedHEVC) error {
	sizes := make(map[image.Point]bool)
	total, largest := 0, 0
	for _, cfg := range configs {
		for size := range cfg.sizes {
			if !sizes[size] {
				sizes[size] = true
				total += size.X * size.Y
				largest = max(largest, size.X*size.Y)
			}
		}
	}
	if total-largest > maxOtherSizes {
		return ErrDecodeBudget
	}
	return nil
}

const (
	// Pixels in all coded sizes but the largest.
	maxOtherSizes = 8_000_000
	maxHEIFSlices = 64
)

type checkedHEVC struct {
	*hevc.Config
	hasSPS bool
	sizes  map[image.Point]bool
}

func checkHEVCConfig(data []byte) (*checkedHEVC, error) {
	// Cap the configuration before the library builds its NAL slice.
	if len(data) > 64<<10 {
		return nil, ErrDecodeBudget
	}
	config, err := hevc.ParseConfig(data)
	if err != nil || len(config.NALUnits) > maxHEIFEntries {
		return nil, ErrDecodeBudget
	}
	c := &checkedHEVC{Config: config, sizes: make(map[image.Point]bool)}
	for _, raw := range config.NALUnits {
		// Read the NAL's own type, just as DecodeNAL does. An array label
		// in the container cannot vouch for the units it contains.
		nal, ok := hevc.ParseNAL(raw)
		if !ok {
			return nil, ErrDecodeBudget
		}
		switch {
		case nal.Type.IsVCL():
			// Pictures belong in the item, not in its configuration.
			return nil, ErrDecodeBudget
		case nal.Type == hevc.NALSPS:
			if !c.matches(nal) {
				return nil, ErrDecodeBudget
			}
			c.hasSPS = true
		}
	}
	return c, nil
}

func (c *checkedHEVC) matches(nal hevc.NALUnit) bool {
	chroma, lumaBits, chromaBits, ok := hevc.SPSFormat(nal.RBSP)
	if !ok || chroma != c.ChromaFormat || lumaBits != c.BitDepthLuma || chromaBits != c.BitDepthChroma {
		return false
	}
	size, ok := spsSize(nal.RBSP)
	if ok {
		c.sizes[size] = true
	}
	return ok
}

// HEIF uses length-prefixed NALs. A later in-band SPS can replace the
// configuration, so check every SPS, including those after a slice.
func (c *checkedHEVC) checkSample(sample *heifSample, remaining *int) error {
	seen, pictures, segments := c.hasSPS, 0, 0
	for len(sample.spans) > 0 {
		if *remaining == 0 {
			return ErrDecodeBudget
		}
		(*remaining)--
		var header [6]byte
		prefix := 4 - c.LengthSize
		if err := sample.take(int64(c.LengthSize+2), header[prefix:]); err != nil {
			return err
		}
		size := int64(binary.BigEndian.Uint32(header[:4]))
		if size < 2 {
			return ErrDecodeBudget
		}
		typ := hevc.NALType(header[4] >> 1 & 63)
		if typ != hevc.NALSPS {
			// The decoder skips every layer but the first.
			layer := header[4]&1<<5 | header[5]>>3
			if typ.IsVCL() && layer == 0 {
				if !seen || size < 3 {
					return ErrDecodeBudget
				}
				first, err := sample.startsPicture(typ)
				if err != nil {
					return err
				}
				if first {
					pictures++
				}
				segments++
				size--
			}
			if pictures > 1 || segments > maxHEIFSlices {
				return ErrDecodeBudget
			}
			if err := sample.take(size-2, nil); err != nil {
				return err
			}
			continue
		}
		if size > 64<<10 {
			return ErrDecodeBudget
		}
		raw := make([]byte, size)
		copy(raw, header[4:])
		if err := sample.take(size-2, raw[2:]); err != nil {
			return err
		}
		nal, ok := hevc.ParseNAL(raw)
		if !ok || !c.matches(nal) {
			return ErrDecodeBudget
		}
		seen = true
	}
	if !seen {
		return ErrDecodeBudget
	}
	return nil
}

// An image item is one self-contained picture, so it must be IDR. It may
// span several slices. The first bit after the NAL header marks the first.
func (s *heifSample) startsPicture(typ hevc.NALType) (bool, error) {
	if !typ.IsIDR() {
		return false, ErrDecodeBudget
	}
	var b [1]byte
	err := s.take(1, b[:])
	return b[0]&0x80 != 0, err
}

// An item's length prefixes and SPS may straddle extents. A nil destination
// advances over slice data without fetching or buffering the full image.
type heifSample struct {
	data  *io.SectionReader
	spans []heifExtent
}

func (s *heifSample) take(n int64, dst []byte) error {
	for n > 0 {
		if len(s.spans) == 0 {
			return ErrDecodeBudget
		}
		part := &s.spans[0]
		size := s.data.Size()
		if size <= 0 || part.off > math.MaxInt64 || part.off >= uint64(size) {
			return ErrDecodeBudget
		}
		left := uint64(size) - part.off
		if part.size == 0 {
			part.size = left
		}
		if part.size > left || part.size > maxHEIFItem {
			return ErrDecodeBudget
		}
		count := min(n, int64(part.size))
		if dst != nil {
			if _, err := s.data.ReadAt(dst[:count], int64(part.off)); err != nil {
				return err
			}
			dst = dst[count:]
		}
		part.off += uint64(count)
		part.size -= uint64(count)
		n -= count
		if part.size == 0 {
			s.spans = s.spans[1:]
		}
	}
	return nil
}
