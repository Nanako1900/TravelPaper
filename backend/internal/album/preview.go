package album

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/gen2brain/h265/heic"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

func (s *Service) enterDecoder(ctx context.Context) error {
	select {
	case s.decoder <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *Service) leaveDecoder() { <-s.decoder }

func clientImage(b []byte) (image.Image, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || !safeSize(cfg.Width, cfg.Height) || max(cfg.Width, cfg.Height) > 2048 || !validAspect(cfg.Width, cfg.Height) {
		return nil, fs.ErrInvalid
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	m := inspect(io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b))), "image/jpeg")
	return orient(img, m.orientation), nil
}

func decode(src *source) (img image.Image, tag int, err error) {
	defer func() {
		if recover() != nil {
			img = nil
			err = fs.ErrInvalid
		}
	}()
	typ := src.p.MIME
	var layout heifLayout
	var limit int
	var config func(io.Reader) (image.Config, error)
	var read func(io.Reader) (image.Image, error)
	switch typ {
	case "image/jpeg":
		config, read = jpeg.DecodeConfig, jpeg.Decode
	case "image/png":
		config, read = png.DecodeConfig, png.Decode
	case "image/gif":
		config, read = gif.DecodeConfig, gif.Decode
	case "image/tiff":
		config, read = tiff.DecodeConfig, tiff.Decode
	case "image/webp":
		config, read = webp.DecodeConfig, webp.Decode
	case "image/heic", "image/heif":
		var ok bool
		layout, ok = heifHeader(src.Reader())
		if !ok {
			return nil, 0, fs.ErrInvalid
		}
		if err = layout.checkHEVC(src.Reader()); err != nil {
			return nil, 0, err
		}
		config = heic.DecodeConfig
		read = func(r io.Reader) (image.Image, error) {
			return heifImage(r, limit)
		}
	default:
		return nil, 0, fs.ErrInvalid
	}
	cfg, err := config(src.Reader())
	if err != nil {
		return nil, 0, err
	}
	limit = frameLimit(typ, cfg.ColorModel, layout, src.p.Size)
	if !safeSize(cfg.Width, cfg.Height) || cfg.Width*cfg.Height > limit {
		return nil, 0, ErrDecodeBudget
	}
	switch typ {
	case "image/jpeg":
		n, e := jpegFrameBytes(src.Reader(), cfg)
		if e != nil {
			return nil, 0, e
		}
		if n > decodeBytes {
			return nil, 0, ErrDecodeBudget
		}
	case "image/png":
		// Adam7 allocates pass images alongside the final raster. The
		// interlace method is the last byte of the validated IHDR.
		var interlace [1]byte
		if _, e := src.Reader().ReadAt(interlace[:], 28); e != nil {
			return nil, 0, e
		}
		if interlace[0] != 0 && cfg.Width*cfg.Height > limit/2 {
			return nil, 0, ErrDecodeBudget
		}
	}
	img, err = read(src.Reader())
	if err != nil {
		return nil, 0, err
	}
	if !safeSize(img.Bounds().Dx(), img.Bounds().Dy()) || img.Bounds().Dx()*img.Bounds().Dy() > limit {
		return nil, 0, ErrDecodeBudget
	}
	tag = layout.orientation
	if tag == 0 {
		tag = inspect(src.Reader(), typ).orientation
	}
	return img, tag, nil
}

func orient(src image.Image, tag int) image.Image {
	if tag < 2 || tag > 8 {
		return src
	}
	b := src.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	transforms := [...]f64.Aff3{2: {-1, 0, w, 0, 1, 0}, 3: {-1, 0, w, 0, -1, h}, 4: {1, 0, 0, 0, -1, h}, 5: {0, 1, 0, 1, 0, 0}, 6: {0, -1, h, 1, 0, 0}, 7: {0, -1, h, -1, 0, w}, 8: {0, 1, 0, -1, 0, w}}
	if tag >= 5 {
		b = image.Rect(0, 0, b.Dy(), b.Dx())
	}
	dst := image.NewRGBA(b)
	draw.NearestNeighbor.Transform(dst, transforms[tag], src, src.Bounds(), draw.Src, nil)
	return dst
}

func encode(img image.Image, edge, tag int) ([]byte, error) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	longest := max(w, h)
	if longest > edge {
		w = max(1, (w*edge+longest/2)/longest)
		h = max(1, (h*edge+longest/2)/longest)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, orient(dst, tag), &jpeg.Options{Quality: 86}); err != nil {
		return nil, err
	}
	if buf.Len() > PreviewLimit {
		return nil, fs.ErrInvalid
	}
	return buf.Bytes(), nil
}

func (s *Service) small(ctx context.Context, k Key) ([]byte, error) {
	r, err := s.Files.OpenAlbum(ctx, k, 0, -1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	raw, err := io.ReadAll(io.LimitReader(r, PreviewLimit+1))
	if len(raw) > PreviewLimit {
		return nil, fs.ErrInvalid
	}
	return raw, err
}

func (s *Service) render(ctx context.Context, p Photo) (w, h int, state string, err error) {
	src := source{ctx: ctx, files: s.Files, p: p}
	defer src.Close()
	var img image.Image
	var tag int
	if !p.ClientOnly {
		img, tag, err = decode(&src)
	}
	fallback := p.ClientOnly || err != nil
	if fallback {
		raw, e := s.small(ctx, p.Key(Preview))
		if e != nil {
			if errors.Is(err, ErrDecodeBudget) && errors.Is(e, fs.ErrNotExist) {
				return 0, 0, "none", errors.Join(ErrDecodeBudget, e)
			}
			return 0, 0, "none", e
		}
		img, err = clientImage(raw)
		if err != nil {
			return 0, 0, "none", err
		}
		tag = 1
	}
	// Registration supplied a placeholder. When the original cannot be
	// decoded, use the verified, already upright client JPEG's aspect.
	w, h = img.Bounds().Dx(), img.Bounds().Dy()
	if tag >= 5 {
		w, h = h, w
	}
	for _, size := range []struct {
		part string
		edge int
	}{{Preview, 2048}, {Thumb, 400}} {
		if fallback && size.part == Preview {
			continue
		}
		if ctx.Err() != nil {
			return 0, 0, "none", ctx.Err()
		}
		raw, e := encode(img, size.edge, tag)
		if e != nil {
			return 0, 0, "none", e
		}
		if e = s.Files.PutAlbum(ctx, p.Key(size.part), bytes.NewReader(raw), int64(len(raw))); e != nil {
			return 0, 0, "none", e
		}
	}
	return w, h, "ready", nil
}

// Process renders at most one eligible photo. The database schedules a retry
// after transient failures and turns terminal failures into placeholders.
func (s *Service) Process(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return s.DB.AlbumPreview(ctx, func(ctx context.Context, p Photo) (int, int, string, error) {
		if e := s.enterDecoder(ctx); e != nil {
			return 0, 0, "none", e
		}
		defer s.leaveDecoder()
		return s.render(ctx, p)
	})
}

// Run processes pending previews one at a time until shutdown.
func (s *Service) Run(ctx context.Context, report func(error)) {
	for ctx.Err() == nil {
		worked, err := s.Process(ctx)
		if err != nil && !errors.Is(err, fs.ErrNotExist) && ctx.Err() == nil {
			report(err)
		}
		if !worked {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// Clean expires old rows and retries durable object deletions.
func (s *Service) Clean(ctx context.Context) error {
	return s.DB.AlbumClean(ctx, func(ctx context.Context, p Photo) error {
		for _, part := range []string{Original, Preview, Thumb} {
			if err := s.Files.DeleteAlbum(ctx, p.Key(part)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Cover returns the sanitized large JPEG and the uploader's member name.
func (s *Service) Cover(ctx context.Context, q Scope, id string) ([]byte, string, error) {
	p, err := s.Get(ctx, q, id)
	if err != nil {
		return nil, "", err
	}
	if p.State != "ready" {
		return nil, "", missing()
	}
	if p.Preview != "ready" {
		return nil, "", &core.Error{Code: PreviewNotReady}
	}
	data, err := s.small(ctx, p.Key(Preview))
	return data, p.Name, err
}
