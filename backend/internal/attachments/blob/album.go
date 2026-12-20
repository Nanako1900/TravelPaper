package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

var _ album.Files = store{}

func albumKey(k album.Key) (string, error) {
	if !core.ValidID(k.Book) || !core.ValidID(k.ID) {
		return "", fs.ErrInvalid
	}
	switch k.Part {
	case album.Original, album.Thumb, album.Preview:
		return "album/" + k.Book + "/" + k.ID + "/" + k.Part, nil
	}
	return "", fs.ErrInvalid
}

// The album transaction holds the object lock. Replacing an interrupted
// upload never changes a published original, which cannot enter this path.
func (s store) PutAlbum(ctx context.Context, k album.Key, r io.Reader, n int64) error {
	key, err := albumKey(k)
	if err != nil || n <= 0 {
		return fs.ErrInvalid
	}
	switch b := s.backend.(type) {
	case *local:
		return b.putAlbum(ctx, key, r, n)
	case *remote:
		_, err = b.client.PutObject(ctx, &s3.PutObjectInput{Bucket: &b.bucket, Key: &key, Body: io.LimitReader(r, n), ContentLength: &n}, albumOptions)
		return remoteError(err)
	}
	return fs.ErrInvalid
}

// Use the existing credentials, endpoint restrictions and no-retry policy.
// The SDK must not seek or pre-buffer a stream to sign it. The album verifies
// the declared SHA-256 while streaming; S3 is HTTPS except on loopback.
func albumOptions(o *s3.Options) {
	o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	o.APIOptions = append(o.APIOptions, v4.SwapComputePayloadSHA256ForUnsignedPayloadMiddleware)
	if client, ok := o.HTTPClient.(*http.Client); ok {
		c := *client
		c.Timeout = 15 * time.Minute
		o.HTTPClient = &c
	}
}

func (s store) OpenAlbum(ctx context.Context, k album.Key, offset, n int64) (io.ReadCloser, error) {
	key, err := albumKey(k)
	if err != nil || offset < 0 || n == 0 || n < -1 || n == -1 && offset != 0 {
		return nil, fs.ErrInvalid
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	switch b := s.backend.(type) {
	case *local:
		return b.openAlbum(key, offset, n)
	case *remote:
		in := &s3.GetObjectInput{Bucket: &b.bucket, Key: &key}
		if n > 0 {
			in.Range = aws.String(fmt.Sprintf("bytes=%d-%d", offset, offset+n-1))
		}
		out, e := b.client.GetObject(ctx, in, albumOptions)
		if e != nil {
			return nil, remoteError(e)
		}
		if n > 0 {
			var start, last, total int64
			count, parse := fmt.Sscanf(aws.ToString(out.ContentRange), "bytes %d-%d/%d", &start, &last, &total)
			if count != 3 || parse != nil || start != offset || last != offset+n-1 || total <= last || out.ContentLength != nil && *out.ContentLength != n {
				_ = out.Body.Close()
				return nil, fs.ErrInvalid
			}
		}
		return out.Body, nil
	}
	return nil, fs.ErrInvalid
}

func (s store) DeleteAlbum(ctx context.Context, k album.Key) error {
	key, err := albumKey(k)
	if err != nil {
		return err
	}
	if b, ok := s.backend.(*local); ok {
		root, e := b.open()
		if e != nil {
			return e
		}
		defer func() { _ = root.Close() }()
		for _, path := range []string{key, key + ".part"} {
			if e = root.Remove(path); e != nil && !errors.Is(e, fs.ErrNotExist) {
				return e
			}
		}
		// The directory can still contain the other renditions.
		_ = root.Remove("album/" + k.Book + "/" + k.ID)
		return nil
	}
	return s.backend.Delete(ctx, key)
}

func (s *local) putAlbum(ctx context.Context, key string, r io.Reader, n int64) error {
	root, err := s.open()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err = root.MkdirAll(filepath.Dir(key), 0700); err != nil {
		return err
	}
	tmp := key + ".part"
	if err = root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmp) }()
	if _, err = io.CopyN(f, r, n); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close(), ctx.Err()); err != nil {
		return err
	}
	return root.Rename(tmp, key)
}

func (s *local) openAlbum(key string, off, n int64) (io.ReadCloser, error) {
	root, err := s.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	info, err := regular(root, key)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(key)
	if err != nil {
		return nil, err
	}
	check, err := f.Stat()
	if err != nil || !os.SameFile(info, check) || off > info.Size() || n > info.Size()-off {
		_ = f.Close()
		return nil, fs.ErrInvalid
	}
	if n < 0 {
		return f, nil
	}
	return struct {
		io.Reader
		io.Closer
	}{io.NewSectionReader(f, off, n), f}, nil
}
