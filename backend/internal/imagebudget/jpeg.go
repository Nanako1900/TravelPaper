package imagebudget

import (
	"bufio"
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"io/fs"
)

// DecodeConfig validates the frame but doesn't expose its sampling factors
// or whether it needs a full set of progressive coefficients. Read only
// marker headers and the first SOF, skipping APP payloads by their lengths.
func jpegFrameBytes(r io.ReaderAt, cfg image.Config) (int64, error) {
	b := bufio.NewReader(io.NewSectionReader(r, 0, 4<<20))
	var block [18]byte
	if _, err := io.ReadFull(b, block[:2]); err != nil || block[0] != 0xff || block[1] != 0xd8 {
		return 0, fs.ErrInvalid
	}
	for range 256 {
		prefix, err := b.ReadByte()
		if err != nil || prefix != 0xff {
			return 0, fs.ErrInvalid
		}
		marker, err := b.ReadByte()
		for marker == 0xff && err == nil {
			marker, err = b.ReadByte()
		}
		if err != nil || marker == 0xda || marker == 0xd9 {
			return 0, fs.ErrInvalid
		}
		if _, err = io.ReadFull(b, block[:2]); err != nil {
			return 0, err
		}
		n := int(binary.BigEndian.Uint16(block[:])) - 2
		if n < 0 {
			return 0, fs.ErrInvalid
		}
		if marker != 0xc0 && marker != 0xc1 && marker != 0xc2 {
			if _, err = b.Discard(n); err != nil {
				return 0, err
			}
			continue
		}
		if n < 9 || n > len(block) {
			return 0, fs.ErrInvalid
		}
		if _, err = io.ReadFull(b, block[:n]); err != nil {
			return 0, err
		}
		return jpegSurface(block[:n], cfg, marker == 0xc2)
	}
	return 0, fs.ErrInvalid
}

func jpegSurface(sof []byte, cfg image.Config, progressive bool) (int64, error) {
	components := int(sof[5])
	if sof[0] != 8 || int(binary.BigEndian.Uint16(sof[1:])) != cfg.Height || int(binary.BigEndian.Uint16(sof[3:])) != cfg.Width ||
		components != 1 && components != 3 && components != 4 || len(sof) != 6+3*components {
		return 0, fs.ErrInvalid
	}
	// image/jpeg pads planes to whole MCUs. Grayscale always uses 8x8
	// blocks regardless of the nominal sampling factors in the header.
	mx, my, blocks := 8, 8, 1
	if components != 1 {
		blocks = 0
		for i := range components {
			hv := sof[7+3*i]
			h, v := int(hv>>4), int(hv&15)
			if h < 1 || h > 4 || v < 1 || v > 4 {
				return 0, fs.ErrInvalid
			}
			if i == 0 {
				mx, my = h*8, v*8
			}
			blocks += h * v
		}
	}
	columns, rows := (cfg.Width+mx-1)/mx, (cfg.Height+my-1)/my
	size := int64(columns) * int64(rows) * int64(blocks) * 64
	if progressive {
		size *= 5 // A byte per sample plus one int32 coefficient per sample.
	}
	if components == 4 || cfg.ColorModel == color.RGBAModel {
		size += int64(cfg.Width) * int64(cfg.Height) * 4 // CMYK or RGB conversion.
	}
	return size, nil
}
