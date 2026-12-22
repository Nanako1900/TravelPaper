// Package bookexport assembles a member's offline copy of a travel book.
package bookexport

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Archive holds detached, authorized references and serialized metadata only.
// Neither the transaction nor a View is retained during object or network I/O.
type Archive struct {
	files         []core.Record
	book, history bytes.Buffer
}

// Prepare runs inside Engine.ReadSnapshots. All permissions, file references
// and history pages therefore refer to the same committed revision.
func Prepare(v *changes.View) (*Archive, error) {
	if err := authorize(v); err != nil {
		return nil, err
	}
	v = v.ForExport()
	a := &Archive{}
	if err := a.prepareBook(v); err != nil {
		return nil, diagnostic.At("bookexport", "encode book", err)
	}
	if err := a.prepareHistory(v); err != nil {
		return nil, diagnostic.At("bookexport", "encode history", err)
	}
	return a, nil
}

func authorize(v *changes.View) error {
	// A View can also come from ReadShared. Exports require a bound member.
	_, err := core.Authorize(v.Actor, core.Access{BookID: v.BookID, Deleted: v.Book().DeletedAt != nil}, v.List("member"))
	return err
}

// Write streams verified originals, then the two manifests. The first open
// precedes any output so an HTTP caller can still send its normal error body.
// Never finalize the central directory on a failed or cancelled export.
func (a *Archive) Write(ctx context.Context, w io.Writer, open func(context.Context, core.Record) (object.File, error)) error {
	zw := zip.NewWriter(output{ctx, w})
	var missing []string
	for _, row := range a.files {
		if err := ctx.Err(); err != nil {
			return diagnostic.At("bookexport", "open attachment", err)
		}
		if open == nil {
			return diagnostic.At("bookexport", "open attachment", fs.ErrInvalid)
		}
		file, err := open(ctx, row)
		if errors.Is(err, fs.ErrNotExist) && ctx.Err() == nil {
			// a.files is already filtered by the caller's current access.
			// Never include storage keys, local paths or driver messages.
			missing = append(missing, row.ID)
			continue
		}
		if err != nil {
			return diagnostic.At("bookexport", "open attachment", err)
		}
		// Service.Open also verifies the digest and the sanitized size.
		size, ok := core.Int64(row.Data["size"])
		if !ok || size < 1 || size > object.MaxFileBytes || int64(len(file.Content)) != size {
			return diagnostic.At("bookexport", "check attachment size", fs.ErrInvalid)
		}
		name := "attachments/" + row.ID + "-" + safeName(row.Data.String("filename"))
		if err = writeEntry(ctx, zw, name, zip.Store, file.Content); err != nil {
			return diagnostic.At("bookexport", "write attachment", err)
		}
	}
	if err := writeEntry(ctx, zw, "book.json", zip.Deflate, a.book.Bytes()); err != nil {
		return diagnostic.At("bookexport", "write book", err)
	}
	if err := writeEntry(ctx, zw, "history.json", zip.Deflate, a.history.Bytes()); err != nil {
		return diagnostic.At("bookexport", "write history", err)
	}
	if len(missing) != 0 {
		data, err := json.Marshal(struct {
			IDs []string `json:"attachment_ids"`
		}{missing})
		if err != nil {
			return diagnostic.At("bookexport", "encode missing list", err)
		}
		if err = writeEntry(ctx, zw, "missing.json", zip.Deflate, data); err != nil {
			return diagnostic.At("bookexport", "write missing list", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return diagnostic.At("bookexport", "finish archive", err)
	}
	return diagnostic.At("bookexport", "finish archive", zw.Close())
}

// The ZIP writer may call the destination repeatedly while flushing a
// single block or the central directory. Stop between these writes too.
type output struct {
	ctx context.Context
	dst io.Writer
}

func (o output) Write(p []byte) (int, error) {
	if err := o.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := o.dst.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func writeEntry(ctx context.Context, zw *zip.Writer, name string, method uint16, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dst, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(data, 32<<10) {
		if err = ctx.Err(); err != nil {
			return err
		}
		if _, err = dst.Write(chunk); err != nil {
			return err
		}
	}
	// Even a tiny stored attachment must reach the writer before opening
	// another object. This also surfaces backpressure and failures early.
	return zw.Flush()
}

// DownloadName reserves space for the export extension chosen by the server.
func DownloadName(title, ext string) string {
	name := filename(title, 255-len(ext), false)
	return cmp.Or(strings.Trim(name, " ."), "travelpaper")
}

func safeName(name string) string {
	// The UUID and dash take 37 bytes of a 255-byte path component.
	return cmp.Or(strings.TrimRight(filename(name, 255-37, true), ". "), "_")
}

// Clean before counting bytes. Truncate only at complete rune boundaries.
func filename(name string, limit int, keepExtension bool) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || !unicode.IsPrint(r) {
			return '_'
		}
		return r
	}, name)
	if len(name) <= limit {
		return name
	}
	if limit <= 0 {
		return ""
	}
	ext := ""
	if suffix := path.Ext(name); keepExtension && len(suffix) <= 16 && len(suffix) <= limit {
		ext = suffix
		limit -= len(ext)
	}
	for !utf8.RuneStart(name[limit]) {
		limit--
	}
	return name[:limit] + ext
}
