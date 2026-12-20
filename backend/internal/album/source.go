package album

import (
	"context"
	"io"
	"sync"
)

// source reuses a forward stream for sequential reads. TIFF and HEIF get a
// seekable view without allowing their decoders to buffer the whole input.
type source struct {
	ctx     context.Context
	files   Files
	p       Photo
	mu      sync.Mutex
	current io.ReadCloser
	pos     int64
	seeks   int
}

func (s *source) Reader() *io.SectionReader { return io.NewSectionReader(s, 0, s.p.Size) }
func (s *source) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		_ = s.current.Close()
		s.current = nil
	}
}
func (s *source) ReadAt(b []byte, off int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	if off < 0 || off >= s.p.Size {
		return 0, io.EOF
	}
	if s.current == nil || off != s.pos {
		if s.current != nil {
			_ = s.current.Close()
			s.current = nil
		}
		s.seeks++
		if s.seeks > 1024 {
			return 0, io.ErrUnexpectedEOF
		}
		r, err := s.files.OpenAlbum(s.ctx, s.p.Key(Original), off, s.p.Size-off)
		if err != nil {
			return 0, err
		}
		s.current = r
		s.pos = off
	}
	n, err := io.ReadFull(s.current, b)
	s.pos += int64(n)
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	return n, err
}
