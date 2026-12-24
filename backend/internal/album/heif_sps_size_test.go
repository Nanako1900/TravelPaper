package album

import (
	"bytes"
	"errors"
	"image"
	"io"
	"testing"

	"github.com/gen2brain/h265/hevc"
)

func TestSPSSize(t *testing.T) {
	for _, tc := range []struct {
		name string
		sps  []byte
		want image.Point
	}{
		{"one layer", hevcUnits(t, slicedConfig...)[1], image.Pt(128, 128)},
		{"temporal layers", hevcUnits(t, "QgEEAWAAAAMAkAAAAwAAAwAeAACgECAgWWVlKylZavK4BAAAD6AAAA+gIA==")[0], image.Pt(128, 128)},
		{"padded", encodedSPS(t, image.Pt(200, 300)), image.Pt(208, 304)},
		{"wide", encodedSPS(t, image.Pt(4096, 64)), image.Pt(4096, 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nal, ok := hevc.ParseNAL(tc.sps)
			if !ok || nal.Type != hevc.NALSPS {
				t.Fatal("bad fixture")
			}
			if got, ok := spsSize(nal.RBSP); !ok || got != tc.want {
				t.Fatalf("got %v, %v, want %v", got, ok, tc.want)
			}
			for n := range 15 {
				if _, ok := spsSize(nal.RBSP[:n]); ok {
					t.Errorf("accepted %d bytes", n)
				}
			}
		})
	}
}

func encodedSPS(t *testing.T, size image.Point) []byte {
	t.Helper()
	_, record := codedGray(t, size, 8)
	cfg, err := hevc.ParseConfig(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range cfg.NALUnits {
		if nal, ok := hevc.ParseNAL(u); ok && nal.Type == hevc.NALSPS {
			return u
		}
	}
	t.Fatal("no SPS")
	return nil
}

func TestHEIFCodedSizes(t *testing.T) {
	const (
		wide  = "QgEBA3AAAAMAkAAAAwAAAwCWoACACACAFllZUpMLgEAAAPoAAAMA+gI=" // 4096x2048
		tall  = "QgEBA3AAAAMAkAAAAwAAAwCWoACACACIFllZUpMLgEAAAPoAAAMA+gI=" // 4096x2176
		small = "QgEBA3AAAAMAkAAAAwAAAwBaoAQCAIBZZWVKTC4BAAADA+gAAAMD6Ag=" // 512x512
	)
	picture := hevcSample(t, hevcUnits(t, slicedPicture[0])...)
	for _, tc := range []struct {
		name   string
		sps    []string
		reject bool
	}{
		{"tiles of one size", []string{wide, wide, wide}, false},
		{"a smaller image beside a large one", []string{wide, small}, false},
		{"several large sizes", []string{wide, tall}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := heifLayout{idat: picture, items: map[uint64]*heifItem{}, configs: map[uint16][]byte{}}
			for i, sps := range tc.sps {
				id := be32(fixtureLen(t, i+1))[3]
				h.configs[uint16(id)] = hevcRecord(t, hevcUnits(t, sps)...)
				h.coded = append(h.coded, uint64(id))
				h.items[uint64(id)] = &heifItem{method: 1, spans: []heifExtent{{size: uint64(len(picture))}}}
				h.associations = append(h.associations, append(be32(0, 1), 0, id, 1, id))
			}
			err := h.checkHEVC(nil)
			if tc.reject && !errors.Is(err, ErrDecodeBudget) || !tc.reject && err != nil {
				t.Fatalf("unexpected verdict: %v", err)
			}
		})
	}
}

// Sizes count whether the SPS is in the configuration or in the item.
func TestHEIFCollectsSizes(t *testing.T) {
	config := hevcUnits(t, slicedConfig...)
	cfg, err := checkHEVCConfig(hevcRecord(t, config...))
	if err != nil {
		t.Fatal(err)
	}
	other := image.Pt(256, 64)
	data := hevcSample(t, encodedSPS(t, other))
	sample := heifSample{data: io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))), spans: []heifExtent{{size: uint64(len(data))}}}
	remaining := maxHEIFEntries
	if err = cfg.checkSample(&sample, &remaining); err != nil {
		t.Fatal(err)
	}
	if len(cfg.sizes) != 2 || !cfg.sizes[image.Pt(128, 128)] || !cfg.sizes[other] {
		t.Fatalf("got %v", cfg.sizes)
	}
}

func TestHEIFSliceCount(t *testing.T) {
	units := hevcUnits(t, slicedPicture...)
	record := hevcRecord(t, hevcUnits(t, slicedConfig...)...)
	for _, count := range []int{maxHEIFSlices, maxHEIFSlices + 1} {
		sample := hevcSample(t, units[0])
		for range count - 1 {
			sample = append(sample, hevcSample(t, units[1])...)
		}
		h := heifLayout{
			coded: []uint64{1}, idat: sample,
			items:        map[uint64]*heifItem{1: {method: 1, spans: []heifExtent{{size: uint64(len(sample))}}}},
			configs:      map[uint16][]byte{1: record},
			associations: [][]byte{append(be32(0, 1), 0, 1, 1, 1)},
		}
		err := h.checkHEVC(nil)
		if count > maxHEIFSlices && !errors.Is(err, ErrDecodeBudget) || count <= maxHEIFSlices && err != nil {
			t.Errorf("%d slices: %v", count, err)
		}
	}
}
