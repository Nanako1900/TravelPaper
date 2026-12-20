package album

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (s *Service) transfer(ctx context.Context, q Scope, id string, fn func(Photo) error) error {
	if !core.ValidID(id) {
		return missing()
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return busy()
	}
	return s.DB.AlbumLock(ctx, id, func() error {
		var p Photo
		err := s.access(ctx, q, Write, func(v Session) error {
			var e error
			p, e = v.Tx.Photo(id)
			if e != nil {
				return e
			}
			if p.User != v.Actor.UserID || p.State == "deleted" {
				return missing()
			}
			return nil
		})
		if err != nil {
			return err
		}
		return fn(p)
	})
}

// Upload streams a single original. Only a verified, committed receipt allows completion.
// If the client loses the response, a retry cannot replace a previously accepted original.
func (s *Service) Upload(ctx context.Context, q Scope, id string, r io.Reader) error {
	return s.transfer(ctx, q, id, func(p Photo) error {
		if p.Received {
			return nil
		}
		if p.Size > s.Max {
			return core.ErrTooLarge
		}
		typ, err := s.storeOriginal(ctx, p, r)
		if err != nil {
			return err
		}
		return s.access(ctx, q, Write, func(v Session) error {
			current, e := v.Tx.Photo(id)
			if e != nil {
				return e
			}
			if current.User != v.Actor.UserID || current.State != "uploading" {
				return missing()
			}
			current.MIME = typ
			current.Received = true
			_, e = v.Tx.Update(current)
			return e
		})
	})
}

type digestReader struct {
	ctx context.Context
	r   io.Reader
	n   int64
	err error
}

func (d *digestReader) Read(buf []byte) (int, error) {
	if e := d.ctx.Err(); e != nil {
		return 0, e
	}
	n, e := d.r.Read(buf)
	d.n += int64(n)
	d.err = e
	return n, e
}

func (s *Service) storeOriginal(ctx context.Context, p Photo, r io.Reader) (string, error) {
	var header [512]byte
	n, err := io.ReadFull(r, header[:min(p.Size, 512)])
	if err != nil {
		return "", ErrMismatch
	}
	typ, video := sniff(header[:n])
	if video {
		return "", &core.Error{Code: VideoNotSupported}
	}
	hash := sha256.New()
	stream := &digestReader{ctx: ctx, r: io.TeeReader(io.MultiReader(bytes.NewReader(header[:n]), r), hash)}
	key := p.Key(Original)
	err = s.Files.PutAlbum(ctx, key, stream, p.Size)
	if err == nil && stream.n == p.Size {
		var more [1]byte
		if _, end := io.ReadFull(r, more[:]); end == io.EOF && hex.EncodeToString(hash.Sum(nil)) == p.Hash {
			return typ, nil
		}
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if e := s.Files.DeleteAlbum(clean, key); e != nil {
		return "", e
	}
	if err != nil && stream.err == nil {
		return "", err
	}
	return "", ErrMismatch
}

// ClientPreview accepts a bounded JPEG and stores only a fresh encoding.
func (s *Service) ClientPreview(ctx context.Context, q Scope, id string, r io.Reader) error {
	return s.transfer(ctx, q, id, func(p Photo) error {
		if p.State == "ready" {
			return nil
		}
		// The sanitized JPEG occupies the private preview slot. It remains
		// invisible until both renditions are ready. A server decode wins.
		key := p.Key(Preview)
		old, err := s.Files.OpenAlbum(ctx, key, 0, -1)
		if err == nil {
			_ = old.Close()
			return nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(r, PreviewLimit+1))
		if err != nil {
			return err
		}
		if len(raw) > PreviewLimit {
			return core.ErrTooLarge
		}
		img, err := clientImage(raw)
		if err != nil {
			return core.Invalid("file")
		}
		clean, err := encode(img, 2048, 1)
		if err != nil {
			return core.Invalid("file")
		}
		return s.Files.PutAlbum(ctx, key, bytes.NewReader(clean), int64(len(clean)))
	})
}

// Complete publishes a verified original and records a single upload event.
func (s *Service) Complete(ctx context.Context, q Scope, id string) (out Photo, err error) {
	err = s.transfer(ctx, q, id, func(p Photo) error {
		if p.State == "ready" {
			out = p
			return nil
		}
		if !p.Received {
			return ErrMismatch
		}
		src := source{ctx: ctx, files: s.Files, p: p}
		defer src.Close()
		meta := inspect(src.Reader(), p.MIME)
		return s.access(ctx, q, Write, func(v Session) error {
			current, e := v.Tx.Photo(id)
			if e != nil {
				return e
			}
			if current.User != v.Actor.UserID || current.State != "uploading" || !current.Received {
				return missing()
			}
			loc, e := time.LoadLocation(v.Zone)
			if e != nil {
				return e
			}
			if taken := meta.taken(loc); taken != nil {
				current.Taken = taken
				current.Source = "embedded"
			}
			if meta.dng {
				current.MIME = "image/x-adobe-dng"
			}
			if current.Auto && current.Taken != nil {
				date := current.Taken.In(loc).Format(time.DateOnly)
				if date >= v.Start && date <= v.End {
					current.Date = &date
				}
			}
			current.State = "ready"
			current.NeedsClientPreview = false
			out, e = v.Tx.Update(current)
			if e != nil {
				return e
			}
			return v.Tx.RecordUpload(out)
		})
	})
	return
}
