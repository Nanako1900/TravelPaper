package album

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"testing"
	"time"
)

func TestHEIFLimitsBeforeContainerAllocations(t *testing.T) {
	// A length-only iloc v0 with one item, no base offset and a 32-bit extent.
	one := []byte{0, 0, 0, 0, 4, 0, 0, 1, 0, 1, 0, 0, 0, 1, 0, 0, 0, 8}
	var layout heifLayout
	if !layout.locations(one, 16) || layout.lengths[1] != 8 {
		t.Fatal("valid HEIF extent rejected")
	}
	for end := range len(one) {
		var partial heifLayout
		if partial.locations(one[:end], 16) {
			t.Fatalf("accepted %d-byte prefix", end)
		}
	}
	// Repeated references to the same small range must not amplify allocations.
	repeated := bytes.Clone(one)
	repeated[13] = 2
	binary.BigEndian.PutUint32(repeated[14:], maxHEIFItem/2+1)
	repeated = append(repeated, repeated[14:]...)
	var invalid heifLayout
	if invalid.locations(repeated, maxHEIFItem) {
		t.Fatal("oversized HEIF item accepted")
	}
	for _, size := range []uint64{2, 12, math.MaxUint64, maxHEIFHeader + 17} {
		h := binary.BigEndian.AppendUint64([]byte{0, 0, 0, 1, 'm', 'e', 't', 'a'}, size)
		// Declare a large virtual file; supplying only its header is enough
		// to check that the parser never asks for the advertised payload.
		data := &headerOnly{t: t, Reader: bytes.NewReader(h)}
		if _, ok := heifHeader(io.NewSectionReader(data, 0, 1<<34)); ok {
			t.Fatal("invalid HEIF box accepted")
		}
	}
}

type headerOnly struct {
	t *testing.T
	*bytes.Reader
}

func (r *headerOnly) ReadAt(p []byte, off int64) (int, error) {
	if len(p) > 8 || off > 8 {
		r.t.Fatal("read payload of an oversized header")
	}
	return r.Reader.ReadAt(p, off)
}
func TestCameraMetadataOnlyUsesAllowedTagsAndTimezone(t *testing.T) {
	m := metadata{original: "2099:01:02 01:00:01", offset: "+03:00", modified: "2099:01:05 00:00:00"}
	if got := m.taken(time.UTC); got == nil || got.Format(time.RFC3339) != "2099-01-01T22:00:01Z" {
		t.Fatal("wrong EXIF offset or tag priority")
	}
	m.original = "invalid"
	m.modified = "invalid"
	if m.taken(time.UTC) != nil {
		t.Fatal("invalid tags became a date")
	}
}
