package object

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"reflect"
	"testing"
)

func examplePDF() File {
	return File{MIME: "application/pdf", Content: []byte("%PDF-1.7\n"), Thumb: []byte{255, 216, 255, 225}, Pages: [][]byte{{255, 216, 255, 224}, {255, 216, 255, 219}}}
}

func TestObjectFrameBindsEveryRepresentationAndPreservesPageOrder(t *testing.T) {
	f := examplePDF()
	b, h, err := Pack(f)
	if err != nil || len(h) != 64 {
		t.Fatal(h, err)
	}
	got, err := Unpack(b, h)
	if err != nil || !reflect.DeepEqual(got, f) {
		t.Fatal(got, err)
	}
	if len(got.Content) != cap(got.Content) || len(got.Thumb) != cap(got.Thumb) {
		t.Fatal("content slices overlap")
	}
	again, h2, err := Pack(f)
	if err != nil || h != h2 || !bytes.Equal(b, again) {
		t.Fatal("unstable frame")
	}
	for _, pos := range []int{0, 9, len(b) - 1} {
		changed := bytes.Clone(b)
		changed[pos] ^= 1
		if _, err = Unpack(changed, h); !errors.Is(err, fs.ErrInvalid) {
			t.Fatal("digest accepted a changed object", pos)
		}
	}
	for _, bad := range [][]byte{nil, b[:5], b[:len(b)-1], append(bytes.Clone(b), 1), append([]byte("TPF2"), b[4:]...), append([]byte("TPF1\x00"), b[5:]...), binary.BigEndian.AppendUint64([]byte("TPF1\x01"), 0xffffffff)} {
		if _, err = Unpack(bad, digest(bad)); !errors.Is(err, fs.ErrInvalid) {
			t.Fatal("accepted malformed frame", len(bad))
		}
	}
}

func TestObjectFrameBoundsMIMECountAndAggregateSize(t *testing.T) {
	jpeg := func(n int) []byte { buf := make([]byte, n); copy(buf, []byte{255, 216, 255}); return buf }
	for name, alter := range map[string]func(*File){
		"mismatch":    func(f *File) { f.MIME = "image/jpeg"; f.Pages = f.Pages[:1] },
		"format":      func(f *File) { f.MIME = "image/gif"; f.Content = []byte("GIF89a"); f.Pages = f.Pages[:1] },
		"image count": func(f *File) { f.MIME = "image/jpeg"; f.Content = f.Thumb },
		"long":        func(f *File) { f.Content = append(f.Content, make([]byte, MaxFileBytes)...) },
		"no pages":    func(f *File) { f.Pages = nil },
		"many": func(f *File) {
			for len(f.Pages) <= MaxPages {
				f.Pages = append(f.Pages, f.Thumb)
			}
		},
		"thumb":      func(f *File) { f.Thumb = f.Content },
		"thumb size": func(f *File) { f.Thumb = jpeg(MaxThumbBytes + 1) },
		"page type":  func(f *File) { f.Pages[1] = f.Content },
		"total":      func(f *File) { f.Pages[0] = jpeg(MaxPreviewBytes - len(f.Pages[1]) + 1) },
	} {
		t.Run(name, func(t *testing.T) {
			f := examplePDF()
			alter(&f)
			if b, h, err := Pack(f); !errors.Is(err, fs.ErrInvalid) || b != nil || h != "" {
				t.Fatalf("returned %d bytes, digest %q, err %v", len(b), h, err)
			}
		})
	}
	f := examplePDF()
	f.Thumb = jpeg(MaxThumbBytes)
	f.Pages[0] = jpeg(MaxPreviewBytes - len(f.Pages[1]))
	f.Content = append(f.Content, make([]byte, MaxFileBytes-len(f.Content))...)
	b, h, err := Pack(f)
	if err != nil || len(b) > MaxObjectBytes {
		t.Fatal("boundary rejected", err)
	}
	if _, err = Unpack(b, h); err != nil {
		t.Fatal("cannot read largest object", err)
	}
}
