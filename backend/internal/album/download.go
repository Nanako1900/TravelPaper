package album

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// CreateDownload lets the browser stream the response with its ordinary
// session cookie. A ticket alone never grants access to the book.
func (s *Service) CreateDownload(ctx context.Context, q Scope, ids []string) (result core.Data, err error) {
	err = s.access(ctx, q, Ticket, func(v Session) error {
		if v.Actor.Via != core.Web || q.SessionHash == ([32]byte{}) {
			return missing()
		}
		if len(ids) < 1 || len(ids) > 10000 {
			return core.Invalid("ids")
		}
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			if !core.ValidID(id) || seen[id] {
				return core.Invalid("ids")
			}
			seen[id] = true
		}
		var raw [32]byte
		if _, e := rand.Read(raw[:]); e != nil {
			return e
		}
		ticket := base64.RawURLEncoding.EncodeToString(raw[:])
		expires, e := v.Tx.Issue(sha256.Sum256([]byte(ticket)), q.SessionHash, ids)
		if e != nil {
			return e
		}
		result = core.Data{"selection": ticket, "expires_at": expires}
		return nil
	})
	return
}

// Download holds the account lock until the entire response has been sent.
func (s *Service) Download(ctx context.Context, q Scope, f Filter, send func(context.Context, []Photo, string) error) error {
	if f.Uploading || f.Deleted || f.Limit != 0 || f.Cursor != "" {
		return core.Invalid("query")
	}
	if err := f.Validate(); err != nil {
		return err
	}
	return s.DB.AlbumLock(ctx, "zip:"+q.Actor.UserID, func(ctx context.Context) error {
		select {
		case s.downloads <- struct{}{}:
			defer func() { <-s.downloads }()
		default:
			return busy()
		}
		var rows []Photo
		var start, zone string
		mode := Read
		if f.Selection != "" && !f.Head {
			mode = Ticket
		}
		err := s.access(ctx, q, mode, func(v Session) error {
			if v.Actor.Via != core.Web {
				return &core.Error{Code: core.HumanOnly}
			}
			var e error
			if f.Selection != "" {
				raw, invalid := base64.RawURLEncoding.Strict().DecodeString(f.Selection)
				if len(f.Selection) != 43 || invalid != nil || len(raw) != 32 || q.SessionHash == ([32]byte{}) {
					return missing()
				}
				f.IDs, e = v.Tx.Redeem(sha256.Sum256([]byte(f.Selection)), q.SessionHash, f.Head)
				if e != nil {
					return e
				}
			}
			rows, e = v.Tx.List(f)
			start, zone = v.Start, v.Zone
			if e == nil && f.IDs != nil && len(rows) != len(f.IDs) {
				return missing()
			}
			return e
		})
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			return err
		}
		for i := range rows {
			p := &rows[i]
			p.Created = p.Created.In(loc)
			if p.Taken != nil {
				p.Taken = new(p.Taken.In(loc))
			}
		}
		return send(ctx, rows, start)
	})
}

const nameLimit = 225

func trimName(s string, n int) string {
	trim := func(r rune) bool { return r == '.' || unicode.IsSpace(r) }
	s = strings.TrimFunc(s, trim)
	if len(s) > n {
		for !utf8.RuneStart(s[n]) {
			n--
		}
		s = strings.TrimRightFunc(s[:n], trim)
	}
	if s == "" {
		return "_"
	}
	return s
}

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune("/\\:*\"<>|", r) {
			return '_'
		}
		return r
	}, norm.NFC.String(s))
	s = strings.ReplaceAll(trimName(s, nameLimit), "..", "_")
	base, _, _ := strings.Cut(strings.ToUpper(s), ".")
	switch strings.TrimSpace(base) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return trimName("_"+s, nameLimit)
	}
	return s
}

func archiveFilename(raw string, serial int) string {
	// Keep a reasonable extension and the collision suffix within the byte
	// budget, truncating only at UTF-8 boundaries.
	file := safeName(raw)
	ext := path.Ext(file)
	if originalExt := path.Ext(strings.TrimSpace(raw)); len(originalExt) > 1 && len(originalExt) <= 32 && len(raw) > nameLimit {
		ext = "." + safeName(originalExt[1:])
	}
	if len(ext) > 32 {
		ext = ""
	}
	stem := strings.TrimSuffix(file, ext)
	suffix := ""
	if serial > 1 {
		suffix = " (" + strconv.Itoa(serial) + ")"
	}
	return trimName(stem, nameLimit-len(suffix)-len(ext)) + suffix + ext
}

func archivePath(p Photo, start time.Time, names map[string]int) string {
	day := "未归类"
	if p.Date != nil {
		date, _ := time.Parse(time.DateOnly, *p.Date)
		day = fmt.Sprintf("第%d天 %s", int(date.Sub(start)/(24*time.Hour))+1, date.Format("01-02"))
	}
	if p.Item != nil {
		day += "/" + safeName(p.Title)
	}
	prefix := day + "/" + safeName(p.Name) + "/"
	candidate := prefix + archiveFilename(p.Filename, 1)
	base := strings.ToLower(candidate)
	for i := max(2, names[base]+1); names[strings.ToLower(candidate)] != 0; i++ {
		candidate = prefix + archiveFilename(p.Filename, i)
		names[base] = i
	}
	names[strings.ToLower(candidate)] = 1
	return candidate
}

// Stream copies a validated fixed-length object, checking cancellation
// between bounded reads even for local files with a fast ReaderFrom path.
func Stream(ctx context.Context, w io.Writer, r io.Reader, n int64) error {
	return stream(ctx, w, r, n, make([]byte, 64<<10))
}

func stream(ctx context.Context, w io.Writer, r io.Reader, n int64, buf []byte) error {
	for n > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		m, err := r.Read(buf[:min(int64(len(buf)), n)])
		if m > 0 {
			if e := ctx.Err(); e != nil {
				return e
			}
			written, e := w.Write(buf[:m])
			if e != nil {
				return e
			}
			if written != m {
				return io.ErrShortWrite
			}
			n -= int64(m)
		}
		if err != nil && n != 0 {
			return err
		}
		if m == 0 {
			return io.ErrNoProgress
		}
	}
	return ctx.Err()
}

// Zip streams a stored ZIP64 archive with one open original at a time.
func (s *Service) Zip(ctx context.Context, w io.Writer, photos []Photo, start string) error {
	first, err := time.Parse(time.DateOnly, start)
	if err != nil {
		return fs.ErrInvalid
	}
	names := make(map[string]int, len(photos))
	zw := zip.NewWriter(w)
	var missing []string
	buf := make([]byte, 64<<10)
	for _, p := range photos {
		if err = ctx.Err(); err != nil {
			return err
		}
		stamp := p.Created
		if p.Taken != nil {
			stamp = *p.Taken
		}
		r, e := s.Files.OpenAlbum(ctx, p.Key(Original), 0, -1)
		if errors.Is(e, fs.ErrNotExist) {
			missing = append(missing, p.ID)
			continue
		}
		if e != nil {
			return e
		}
		header := &zip.FileHeader{Name: archivePath(p, first, names), Method: zip.Store, Modified: stamp}
		file, e := zw.CreateHeader(header)
		if e == nil {
			e = zw.Flush()
		}
		if e != nil {
			_ = r.Close()
			return e
		}
		e = stream(ctx, file, r, p.Size, buf)
		closeErr := r.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if len(missing) > 0 {
		index, e := zw.CreateHeader(&zip.FileHeader{Name: "missing.txt", Method: zip.Store})
		if e != nil {
			return e
		}
		for _, id := range missing {
			if err = ctx.Err(); err != nil {
				return err
			}
			if _, e = io.WriteString(index, id+"\n"); e != nil {
				return e
			}
		}
	}
	return zw.Close()
}
