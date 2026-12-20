package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/logging"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// S3Config addresses a private, unversioned bucket supporting conditional PUT.
type S3Config struct {
	Endpoint, Region, Bucket string
	AccessKey, SecretKey     string
}

type remote struct {
	bucket string
	client *s3.Client
}

// OpenS3 constructs an SDK client without consulting ambient credentials or
// contacting the endpoint. Only explicit loopback IPs may use plaintext.
func OpenS3(c S3Config) (object.Store, error) {
	if !validEndpoint(c.Endpoint) || !label.MatchString(c.Region) || !validBucket(c.Bucket) ||
		!accessKey.MatchString(c.AccessKey) || !secretKey.MatchString(c.SecretKey) {
		return nil, diagnostic.At("attachments", "configure object storage", fs.ErrInvalid)
	}
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(c.Endpoint),
		Region:       c.Region,
		Credentials:  credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, ""),
		UsePathStyle: true,
		Logger:       logging.Nop{},
		Retryer:      aws.NopRetryer{},
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &s3Transport{endpoint: c.Endpoint, transport: &http.Transport{
				DisableCompression:     true,
				IdleConnTimeout:        time.Minute,
				MaxResponseHeaderBytes: 64 << 10,
			}},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	})
	return store{backend: &remote{bucket: c.Bucket, client: client}}, nil
}

var (
	label     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	accessKey = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,256}$`)
	secretKey = regexp.MustCompile(`^[!-~]{1,1000}$`)
)

func validEndpoint(endpoint string) bool {
	if len(endpoint) > 512 || strings.ContainsAny(endpoint, "?#") {
		return false
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.Path != "" || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if u.Port() != "" {
		port, portErr := strconv.ParseUint(u.Port(), 10, 16)
		if portErr != nil || port == 0 {
			return false
		}
	}
	host := u.Hostname()
	addr, err := netip.ParseAddr(host)
	if err == nil {
		if addr.Zone() != "" || addr.Is4() && strings.HasPrefix(u.Host, "[") {
			return false
		}
		return u.Scheme == "https" || u.Scheme == "http" && addr.IsLoopback()
	}
	return u.Scheme == "https" && !strings.ContainsAny(u.Host, "[]") && validDNS(strings.ToLower(host))
}

func validDNS(host string) bool {
	if len(host) > 253 {
		return false
	}
	for part := range strings.SplitSeq(host, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

func validBucket(name string) bool {
	if len(name) < 3 || len(name) > 63 || !validDNS(name) {
		return false
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return false
	}
	for _, prefix := range []string{"xn--", "sthree-", "amzn-s3-demo-"} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	for _, suffix := range []string{"-s3alias", "--ol-s3", ".mrap", "--x-s3", "--table-s3"} {
		if strings.HasSuffix(name, suffix) {
			return false
		}
	}
	return true
}

// Cap non-object response bodies before the SDK parses error XML. GET object
// bytes are bounded separately in readObject, even with chunked encoding.
type s3Transport struct {
	endpoint  string
	transport *http.Transport
}

func (c *s3Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.EqualFold(r.URL.Scheme+"://"+r.URL.Host, c.endpoint) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, errRemote
	}
	resp, err := c.transport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if r.Method == http.MethodGet && r.Header.Get("Range") != "" && resp.StatusCode == http.StatusPartialContent {
		return resp, nil
	}
	if r.Method == http.MethodGet && resp.StatusCode/100 == 2 && resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, errRemote
	}
	if r.Method != http.MethodGet || resp.StatusCode != http.StatusOK {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.LimitReader(resp.Body, 64<<10), resp.Body}
	}
	return resp, nil
}

func (s *remote) Put(ctx context.Context, key string, data []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, Body: bytes.NewReader(data),
		IfNoneMatch: aws.String("*"),
	})
	return remoteError(err)
}

func (s *remote) Get(ctx context.Context, key string) ([]byte, error) {
	obj, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return nil, remoteError(err)
	}
	defer func() { _ = obj.Body.Close() }()
	size := int64(-1)
	if obj.ContentLength != nil {
		size = *obj.ContentLength
	}
	data, err := readObject(ctx, obj.Body, size)
	return data, remoteError(err)
}

func (s *remote) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	if err = remoteError(err); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

var errRemote = errors.New("object storage request failed")

// Never propagate SDK errors. They can retain headers, response bodies,
// request IDs and credentials, including data supplied by the remote server.
func remoteError(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{context.Canceled, context.DeadlineExceeded, fs.ErrInvalid, io.ErrUnexpectedEOF} {
		if errors.Is(err, known) {
			return known
		}
	}
	if resp, ok := errors.AsType[*smithyhttp.ResponseError](err); ok {
		switch resp.HTTPStatusCode() {
		case http.StatusNotFound:
			// A missing bucket is a deployment error. Do not mark a cleanup
			// complete unless the object itself is known to be absent.
			if api, found := errors.AsType[smithy.APIError](err); found &&
				(api.ErrorCode() == "NoSuchKey" || api.ErrorCode() == "NotFound") {
				return fs.ErrNotExist
			}
		case http.StatusPreconditionFailed:
			return fs.ErrExist
		case http.StatusUnauthorized, http.StatusForbidden:
			return fs.ErrPermission
		}
	}
	return errRemote
}
