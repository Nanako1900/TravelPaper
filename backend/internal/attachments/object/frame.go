package object

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io/fs"
	"net/http"
)

// One object contains all representations. A reader cannot mix different
// uploads and deleting the object removes every derivative in one call.
const (
	magic         = "TPF1"
	MaxThumbBytes = 512 << 10
)

// Pack fingerprints the normalized file and all its representations.
// Filenames, ownership, dates and targets live only in the book.
func Pack(f File) ([]byte, string, error) {
	if len(f.Pages) < 1 || len(f.Pages) > MaxPages || !valid(f) {
		return nil, "", fs.ErrInvalid
	}
	size := 5 + 8*(2+len(f.Pages)) + len(f.Content) + len(f.Thumb)
	for _, page := range f.Pages {
		size += len(page)
	}
	buf := make([]byte, 0, size)
	buf = append(buf, magic...)
	buf = binary.AppendUvarint(buf, uint64(len(f.Pages)))
	add := func(b []byte) {
		buf = binary.BigEndian.AppendUint64(buf, uint64(len(b)))
		buf = append(buf, b...)
	}
	add(f.Content)
	add(f.Thumb)
	for _, p := range f.Pages {
		add(p)
	}
	return buf, digest(buf), nil
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func valid(f File) bool {
	if len(f.Content) == 0 || len(f.Content) > MaxFileBytes || http.DetectContentType(f.Content) != f.MIME {
		return false
	}
	switch f.MIME {
	case "image/jpeg", "image/png":
		if len(f.Pages) != 1 {
			return false
		}
	case "application/pdf":
	default:
		return false
	}
	if len(f.Thumb) > MaxThumbBytes || http.DetectContentType(f.Thumb) != "image/jpeg" {
		return false
	}
	total := 0
	for _, p := range f.Pages {
		if len(p) > MaxPreviewBytes-total || http.DetectContentType(p) != "image/jpeg" {
			return false
		}
		total += len(p)
	}
	return true
}

// Unpack checks the database fingerprint before exposing a view of the
// storage buffer. The returned slices may be used until the buffer is freed.
func Unpack(b []byte, want string) (File, error) {
	if len(b) < 5 || len(b) > MaxObjectBytes || !bytes.HasPrefix(b, []byte(magic)) || digest(b) != want {
		return File{}, fs.ErrInvalid
	}
	n := int(b[4])
	if n == 0 || n > MaxPages {
		return File{}, fs.ErrInvalid
	}
	b = b[5:]
	read := func() []byte {
		if len(b) < 8 {
			return nil
		}
		length := binary.BigEndian.Uint64(b)
		b = b[8:]
		if length > uint64(len(b)) {
			return nil
		}
		part := b[:length:length]
		b = b[length:]
		return part
	}
	f := File{Content: read(), Thumb: read(), Pages: make([][]byte, n)}
	for i := range f.Pages {
		f.Pages[i] = read()
	}
	f.MIME = http.DetectContentType(f.Content)
	if len(b) != 0 || !valid(f) {
		return File{}, fs.ErrInvalid
	}
	return f, nil
}
