package raster

import (
	"encoding/binary"
	"image"
	"testing"
)

func TestFitPreservesAspectAndMinimumSize(t *testing.T) {
	for _, tc := range []struct{ input, want image.Point }{
		{image.Pt(3, 5), image.Pt(3, 5)},
		{image.Pt(16, 3), image.Pt(8, 2)},
		{image.Pt(1, 16384), image.Pt(1, 8)},
		{image.Pt(100, 100), image.Pt(8, 8)},
	} {
		if got := Fit(tc.input, 8); got != tc.want {
			t.Errorf("Fit(%v)=%v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestOrientationRequiresOneInlineShort(t *testing.T) {
	tag := []byte{1, 18, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0}
	if Orientation(binary.BigEndian, tag) != 6 {
		t.Fatal("lost rotation")
	}
	for i := range len(tag) {
		if Orientation(binary.BigEndian, tag[:i]) != 0 {
			t.Error("accepted truncated tag")
		}
	}
	for _, index := range []int{0, 3, 7, 9} {
		bad := [12]byte(tag)
		bad[index] = 9
		if Orientation(binary.BigEndian, bad[:]) != 0 {
			t.Errorf("invalid byte %d accepted", index)
		}
	}
}
