package album

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"testing"

	"github.com/gen2brain/h265/heic"
	"github.com/gen2brain/h265/hevc"
)

func generatedHEVC(t *testing.T, depth int) (file, record, sps []byte) {
	t.Helper()
	var b bytes.Buffer
	if err := heic.Encode(&b, image.NewGray(image.Rect(0, 0, 64, 64)), heic.EncodeOptions{BitDepth: depth}); err != nil {
		t.Fatal(err)
	}
	file = b.Bytes()
	h, ok := heifHeader(io.NewSectionReader(bytes.NewReader(file), 0, int64(len(file))))
	if !ok || len(h.configs) != 1 || len(h.coded) != 1 {
		t.Fatal("expected one coded image")
	}
	for _, data := range h.configs {
		record = data
	}
	cfg, err := hevc.ParseConfig(record)
	if err != nil || cfg.LengthSize != 4 || cfg.BitDepthLuma != depth {
		t.Fatal("bad encoder configuration")
	}
	for _, raw := range cfg.NALUnits {
		if nal, valid := hevc.ParseNAL(raw); valid && nal.Type == hevc.NALSPS {
			return file, record, raw
		}
	}
	t.Fatal("encoder did not write an SPS")
	return nil, nil, nil
}

func TestHEIFChecksSPSChromaAndBothDepths(t *testing.T) {
	_, record, _ := generatedHEVC(t, 10)
	if cfg, err := checkHEVCConfig(record); err != nil || !cfg.hasSPS {
		t.Fatal("valid 10-bit SPS rejected")
	}
	for _, index := range []int{16, 17, 18} {
		changed := bytes.Clone(record)
		changed[index] ^= 1
		if _, err := checkHEVCConfig(changed); !errors.Is(err, ErrDecodeBudget) {
			t.Errorf("accepted a mismatch in hvcC byte %d", index)
		}
	}
	if _, err := checkHEVCConfig(record[:len(record)-1]); !errors.Is(err, ErrDecodeBudget) {
		t.Fatal("accepted truncated hvcC")
	}
}

func TestHEIFChecksInBandSPS(t *testing.T) {
	base, _, eight := generatedHEVC(t, 8)
	_, _, ten := generatedHEVC(t, 10)
	// The encoder writes one iloc extent and an mdat at the end. Insert
	// a second SPS into this coded item without altering its valid hvcC.
	loc := bytes.Index(base, []byte("iloc"))
	media := bytes.Index(base, []byte("mdat"))
	if loc < 0 || media < 4 || int(binary.BigEndian.Uint32(base[loc+18:])) != media+4 {
		t.Fatal("unexpected item location")
	}
	for _, tc := range []struct {
		name   string
		nal    []byte
		reject bool
	}{
		{"matching", eight, false}, {"different depth", ten, true}, {"truncated SPS", eight[:3], true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := len(tc.nal)
			if n < 2 || n > 65535 {
				t.Fatal("unexpected test SPS size")
				return
			}
			data := binary.BigEndian.AppendUint32(bytes.Clone(base[:media+4]), uint32(n))
			data = append(data, tc.nal...)
			data = append(data, base[media+4:]...)
			for _, off := range []int{loc + 22, media - 4} {
				binary.BigEndian.PutUint32(data[off:], binary.BigEndian.Uint32(base[off:])+4+uint32(n))
			}
			r := io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
			h, ok := heifHeader(r)
			if !ok {
				t.Fatal("invalid container")
			}
			err := h.checkHEVC(r)
			if tc.reject && !errors.Is(err, ErrDecodeBudget) || !tc.reject && err != nil {
				t.Fatalf("unexpected in-band SPS verdict: %v", err)
			}
		})
	}
}

func TestHEIFInBandSPSAcrossExtents(t *testing.T) {
	_, record, eight := generatedHEVC(t, 8)
	_, _, ten := generatedHEVC(t, 10)
	// The hvcC supplies framing only. Only a matching in-band SPS before
	// the first slice may establish the sample format.
	framing := bytes.Clone(record[:23])
	framing[22] = 0
	cfg, err := checkHEVCConfig(framing)
	if err != nil || cfg.hasSPS {
		t.Fatal("bad framing fixture")
	}
	slice := []byte{0, 0, 0, 3, 0x26, 1, 0}
	for _, tc := range []struct {
		name   string
		units  [][]byte
		reject bool
	}{
		{"absent", nil, true}, {"matching", [][]byte{eight}, false}, {"later mismatch", [][]byte{eight, ten}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data []byte
			for _, unit := range tc.units {
				n := len(unit)
				if n < 2 || n > 65535 {
					t.Fatal("unexpected SPS size")
					return
				}
				data = binary.BigEndian.AppendUint32(data, uint32(n))
				data = append(data, unit...)
			}
			data = append(data, slice...)
			// Split the length field, NAL header and SPS body into
			// non-contiguous pieces of idat. No reads of mdat are needed.
			var spans []heifExtent
			var idat []byte
			for _, v := range data {
				spans = append(spans, heifExtent{off: uint64(len(idat)), size: 1})
				idat = append(idat, v, 0)
			}
			h := heifLayout{
				coded: []uint64{1}, items: map[uint64]*heifItem{1: {method: 1, spans: spans}}, idat: idat,
				configs: map[uint16][]byte{1: framing}, associations: [][]byte{{0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 1, 0x81}},
			}
			e := h.checkHEVC(nil)
			if tc.reject && !errors.Is(e, ErrDecodeBudget) || !tc.reject && e != nil {
				t.Fatalf("unexpected split SPS verdict: %v", e)
			}
		})
	}
}

type heifReadProbe struct {
	*bytes.Reader
	bytesRead int
}

func (p *heifReadProbe) ReadAt(b []byte, off int64) (int, error) {
	n, err := p.Reader.ReadAt(b, off)
	p.bytesRead += n
	return n, err
}

func TestHEIFPreflightSkipsSlicesButChecksLaterSPS(t *testing.T) {
	_, record, _ := generatedHEVC(t, 8)
	_, _, ten := generatedHEVC(t, 10)
	cfg, err := checkHEVCConfig(record)
	if err != nil {
		t.Fatal(err)
	}
	const size = 1 << 20
	data := make([]byte, 4+size)
	binary.BigEndian.PutUint32(data, size)
	data[4], data[5] = 0x26, 1
	n := len(ten)
	if n < 2 || n > 65535 {
		t.Fatal("unexpected SPS size")
		return
	}
	data = binary.BigEndian.AppendUint32(data, uint32(n))
	data = append(data, ten...)
	probe := &heifReadProbe{Reader: bytes.NewReader(data)}
	sample := heifSample{data: io.NewSectionReader(probe, 0, int64(len(data))), spans: []heifExtent{{size: uint64(len(data))}}}
	remaining := maxHEIFEntries
	if err = cfg.checkSample(&sample, &remaining); !errors.Is(err, ErrDecodeBudget) {
		t.Fatal("missed changed SPS after a slice")
	}
	// One more byte than the slice's framing says whether it starts a picture.
	if probe.bytesRead != 7+4+n {
		t.Fatalf("preflight must read only framing, one slice byte and the SPS, got %d bytes", probe.bytesRead)
	}
}
