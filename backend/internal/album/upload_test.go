package album

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"testing"
)

// Refuse a reader that consumes the input before the object store starts,
// or whose buffer grows as the file size increases.
type generatedOriginal struct {
	remaining, consumed int64
	storing             bool
}

func (g *generatedOriginal) Read(buf []byte) (int, error) {
	if g.remaining == 0 {
		return 0, io.EOF
	}
	if len(buf) > 64<<10 || !g.storing && len(buf) > 512 {
		return 0, io.ErrShortBuffer
	}
	n := min(len(buf), int(g.remaining))
	clear(buf[:n])
	g.remaining -= int64(n)
	g.consumed += int64(n)
	return n, nil
}

type boundedSink struct {
	Files
	body    *generatedOriginal
	size    int64
	deleted bool
}

func (f *boundedSink) PutAlbum(_ context.Context, k Key, r io.Reader, n int64) error {
	if k.Part != Original || n != f.size || f.body.consumed != 512 {
		return io.ErrUnexpectedEOF
	}
	f.body.storing = true
	_, err := io.CopyN(io.Discard, r, n)
	return err
}
func (f *boundedSink) DeleteAlbum(context.Context, Key) error { f.deleted = true; return nil }

func TestOriginalStartsStorageAfterSniffingAndHashesEveryByte(t *testing.T) {
	const n = 8 << 20
	h := sha256.New()
	if _, err := io.CopyN(h, &generatedOriginal{remaining: n, storing: true}, n); err != nil {
		t.Fatal(err)
	}
	p := Photo{Filename: "雾川.raw", Size: n, Hash: hex.EncodeToString(h.Sum(nil))}
	for _, extra := range []int64{0, 1, -1} {
		f := &boundedSink{body: &generatedOriginal{remaining: n + extra}, size: n}
		typ, err := New(nil, f).storeOriginal(t.Context(), p, f.body)
		if extra == 0 {
			if err != nil || typ != "application/octet-stream" || f.deleted || f.body.remaining != 0 {
				t.Fatal("incomplete streaming transfer")
			}
		} else if !errors.Is(err, ErrMismatch) || !f.deleted {
			t.Fatal("bad length was not discarded")
		}
	}
}

func TestContentBasedVideoCheckAndUnrecognizedFiles(t *testing.T) {
	for _, data := range [][]byte{
		[]byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00heicmp41"),
		[]byte("\x00\x00\x00\x10ftypqt  \x00\x00\x00\x00"),
		[]byte("RIFF\x00\x00\x00\x00AVI LIST"),
		{26, 69, 223, 163},
	} {
		if _, video := sniff(data); !video {
			t.Error("missed video container")
		}
	}
	for _, data := range [][]byte{[]byte("<svg></svg>"), []byte("%PDF-1.7"), bytes.Repeat([]byte{9}, 32)} {
		if typ, video := sniff(data); video || typ != "application/octet-stream" {
			t.Fatal("unknown file misidentified")
		}
	}
}
