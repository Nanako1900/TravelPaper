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

// Recheck ownership inside every write transaction, including after a
// potentially long transfer. Deletion invalidates an upload immediately.
func (s *Service) withOwned(ctx context.Context, q Scope, id string, fn func(Session, Photo) error) error {
	if !core.ValidID(id) {
		return missing()
	}
	return s.access(ctx, q, Write, func(v Session) error {
		p, err := v.Tx.Photo(id)
		if err != nil {
			return err
		}
		if p.User != v.Actor.UserID || p.State == "deleted" {
			return missing()
		}
		return fn(v, p)
	})
}

func (s *Service) owned(ctx context.Context, q Scope, id string) (p Photo, err error) {
	err = s.withOwned(ctx, q, id, func(_ Session, row Photo) error {
		p = row
		return nil
	})
	return
}

func (s *Service) startUpload(user string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.uploading[user] >= 2 {
		return &core.Error{Code: UploadInProgress}
	}
	select {
	case s.uploads <- struct{}{}:
		s.uploading[user]++
		return nil
	default:
		return busy()
	}
}
func (s *Service) endUpload(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	<-s.uploads
	s.uploading[user]--
	if s.uploading[user] == 0 {
		delete(s.uploading, user)
	}
}

func (s *Service) transfer(ctx context.Context, q Scope, id string, fn func(context.Context, Photo) error) error {
	// Check ownership before exposing whether the object has a live lease.
	if _, err := s.owned(ctx, q, id); err != nil {
		return err
	}
	if err := s.startUpload(q.Actor.UserID); err != nil {
		return err
	}
	defer s.endUpload(q.Actor.UserID)
	return s.DB.AlbumLock(ctx, id, func(ctx context.Context) error {
		p, err := s.owned(ctx, q, id)
		if err != nil {
			return err
		}
		return fn(ctx, p)
	})
}

// Upload streams a single original. Only a verified, committed receipt allows completion.
// If the client loses the response, a retry cannot replace a previously accepted original.
func (s *Service) Upload(ctx context.Context, q Scope, id string, r io.Reader) error {
	return s.transfer(ctx, q, id, func(ctx context.Context, p Photo) error {
		if p.Received {
			return nil
		}
		if p.Size > s.Max {
			return core.ErrTooLarge
		}
		release, err := s.Disk.Reserve(p.Size)
		if err != nil {
			return err
		}
		defer release()
		typ, err := s.storeOriginal(ctx, p, r)
		if err != nil {
			return err
		}
		return s.withOwned(ctx, q, id, func(v Session, current Photo) error {
			if current.State != "uploading" {
				return missing()
			}
			current.MIME = typ
			current.Received = true
			_, e := v.Tx.Update(current)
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
	if typ == "application/octet-stream" && imageSuffix(p.Filename) == "" {
		return "", &core.Error{Code: "unsupported_album_file"}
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
	return s.transfer(ctx, q, id, func(ctx context.Context, p Photo) error {
		if p.Preview == "ready" {
			return nil
		}
		// The sanitized JPEG occupies the private preview slot. It remains
		// invisible until both renditions are ready. A server decode wins.
		key := p.Key(Preview)
		old, err := s.Files.OpenAlbum(ctx, key, 0, -1)
		if err == nil {
			_ = old.Close()
			if p.Preview != "none" {
				return nil
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(r, PreviewLimit+1))
		if err != nil {
			return err
		}
		if len(raw) > PreviewLimit {
			return core.ErrTooLarge
		}
		img, err := s.sanitizedClientJPEG(ctx, raw)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return core.Invalid("file")
		}
		release, err := s.Disk.Reserve(int64(len(img)))
		if err != nil {
			return err
		}
		defer release()
		if err = s.Files.PutAlbum(ctx, key, bytes.NewReader(img), int64(len(img))); err != nil {
			return err
		}
		return s.withOwned(ctx, q, id, func(v Session, current Photo) error {
			if current.State == "ready" {
				return v.Tx.QueuePreview(id)
			}
			return nil
		})
	})
}

func (s *Service) sanitizedClientJPEG(ctx context.Context, raw []byte) ([]byte, error) {
	// A bounded client JPEG may precede every completion. Serialize these
	// separately so an expensive original cannot stall the upload queue.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s.clientDecoder <- struct{}{}:
		defer func() { <-s.clientDecoder }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	img, err := clientImage(raw)
	if err != nil {
		return nil, err
	}
	return encode(img, 2048, 1)
}

// Complete publishes a verified original and records a single upload event.
func (s *Service) Complete(ctx context.Context, q Scope, id string) (out Photo, err error) {
	// Completion reads an immutable, verified original. Only the short
	// publication transaction is exclusive. Retries return the first result.
	p, err := s.owned(ctx, q, id)
	if err != nil {
		return out, err
	}
	if p.State == "ready" {
		return p, nil
	}
	if !p.Received {
		return out, ErrMismatch
	}
	// inspect only reads bounded metadata. A worker holding the pixel
	// decoder must not delay this or another photo's completion.
	src := source{ctx: ctx, files: s.Files, p: p}
	defer src.Close()
	meta := inspect(src.Reader(), p.MIME)
	err = s.withOwned(ctx, q, id, func(v Session, current Photo) error {
		if !current.Received {
			return missing()
		}
		if current.State == "ready" {
			out = current
			return nil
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
	return
}
