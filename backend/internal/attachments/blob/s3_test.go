package blob

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go/logging"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func TestS3Endpoint(t *testing.T) {
	cfg := testConfig()
	for _, endpoint := range []string{
		cfg.Endpoint, "https://objects:9000", "https://[::1]", "http://[::1]:9000", "http://127.0.0.1:9000",
	} {
		cfg.Endpoint = endpoint
		_, err := OpenS3(cfg)
		requireError(t, err, nil)
	}
	for i, endpoint := range []string{
		"", "http://objects.example.invalid", "http://localhost", "http://127.0.0.1.example.invalid",
		"http://192.0.2.1", "http://[127.0.0.1]", "http://[::]", "http://[::1%25eth0]", "http://127.0.0.1:0",
		"ftp://127.0.0.1", "https://", "https://:9000", "https://objects:", "https://objects:65536",
		"https://objects:abc", "https://" + strings.Repeat("abcd.", 51) + "xyz", "https://bad_host", "https://objects..invalid", "https://objects/",
		"https://objects/path", "https://objects?", "https://objects?x", "https://objects#", "https://objects#x",
		"https://" + cfg.AccessKey + ":" + cfg.SecretKey + "@objects.invalid",
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			cfg.Endpoint = endpoint
			s, err := OpenS3(cfg)
			requireError(t, err, fs.ErrInvalid)
			if s != nil {
				t.Fatal("invalid endpoint returned a client")
			}
			requirePrivate(t, err, "configure object storage", cfg.AccessKey, cfg.SecretKey)
		})
	}
}

func TestS3Configuration(t *testing.T) {
	base := testConfig()
	for _, name := range []string{
		"", "ab", strings.Repeat("a", 64), "Objects", "bucket/name", "a..b", "a_b", "-bad", "bad-",
		"xn--bad", "sthree-name", "amzn-s3-demo-name", "bucket-s3alias", "bucket--ol-s3",
		"bucket.mrap", "bucket--x-s3", "bucket--table-s3", "192.0.2.1",
	} {
		cfg := base
		cfg.Bucket = name
		_, err := OpenS3(cfg)
		requireError(t, err, fs.ErrInvalid)
	}
	for _, region := range []string{"", " ", "REGION", "us-east-1/", "x.y", "-x", "x-", strings.Repeat("a", 64)} {
		cfg := base
		cfg.Region = region
		_, err := OpenS3(cfg)
		requireError(t, err, fs.ErrInvalid)
	}
	for _, bad := range []string{"", " ", "\n", strings.Repeat("a", 1001)} {
		cfg := base
		cfg.AccessKey = bad
		_, err := OpenS3(cfg)
		requireError(t, err, fs.ErrInvalid)
		cfg = base
		cfg.SecretKey = bad
		_, err = OpenS3(cfg)
		requireError(t, err, fs.ErrInvalid)
	}
}

func requirePrivate(t *testing.T, err error, step string, markers ...string) {
	t.Helper()
	cause, ok := errors.AsType[*diagnostic.StepError](err)
	if !ok || cause.Module != "attachments" || cause.Step != step {
		t.Fatal("missing safe attachment diagnostic")
	}
	var out bytes.Buffer
	diagnostic.Failure(diagnostic.New(&out, slog.LevelDebug, "", ""), "storage", err)
	if !strings.Contains(out.String(), step) {
		t.Fatal("missing diagnostic step in log")
	}
	for e := err; e != nil; e = errors.Unwrap(e) {
		out.WriteString(e.Error())
	}
	for _, private := range markers {
		if strings.Contains(out.String(), private) {
			t.Fatal("sensitive data in log or error chain")
		}
	}
}

func TestS3SafeErrors(t *testing.T) {
	cfg := testConfig()
	key, marker := core.NewID(), rand.Text()
	s := serve(t, cfg, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.Header().Set("X-Amz-Request-Id", marker)
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "<Error><Code>AccessDenied</Code><Message>"+marker+"</Message></Error>")
	})
	check := func(err error, step string) {
		requireError(t, err, fs.ErrPermission)
		requirePrivate(t, err, step, cfg.AccessKey, cfg.SecretKey, marker, key)
	}
	check(s.Put(t.Context(), key, []byte(marker)), "write object")
	data, err := s.Get(t.Context(), key)
	check(err, "read object")
	if data != nil {
		t.Fatal("returned an error document as object bytes")
	}
	check(s.Delete(t.Context(), key), "delete object")
}

func TestS3MissingBucketIsNotSuccessfulCleanup(t *testing.T) {
	s := serve(t, testConfig(), func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "<Error><Code>NoSuchBucket</Code></Error>")
	})
	key := core.NewID()
	_, err := s.Get(t.Context(), key)
	requireError(t, err, errRemote)
	requireError(t, s.Delete(t.Context(), key), errRemote)
}

func TestS3NoRedirect(t *testing.T) {
	var hits atomic.Int32
	s := serve(t, testConfig(), func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Location", "/other")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		_, _ = io.WriteString(w, "星原")
	})
	data, err := s.Get(t.Context(), core.NewID())
	requireError(t, err, errRemote)
	if data != nil || hits.Load() != 1 {
		t.Fatal("S3 client followed a redirect")
	}
}

func TestS3CancelInFlight(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := serve(t, testConfig(), func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("S3 request was not canceled")
		}
	})
	data, err := s.Get(ctx, core.NewID())
	requireError(t, err, context.Canceled)
	if data != nil {
		t.Fatal("canceled download returned data")
	}
}

func TestS3InvalidResponse(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
		send http.HandlerFunc
	}{
		{"declared oversized", fs.ErrInvalid, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(object.MaxObjectBytes+1))
			w.WriteHeader(http.StatusOK)
		}},
		{"streamed oversized", fs.ErrInvalid, func(w http.ResponseWriter, _ *http.Request) {
			_ = http.NewResponseController(w).Flush()
			block := make([]byte, 32<<10)
			for written := 0; written <= object.MaxObjectBytes; written += len(block) {
				if _, err := w.Write(block); err != nil {
					return
				}
			}
		}},
		{"partial response", errRemote, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte{1})
		}},
		{"truncated", io.ErrUnexpectedEOF, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "2")
			_, _ = w.Write([]byte{1})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := serve(t, testConfig(), tc.send)
			data, err := s.Get(t.Context(), core.NewID())
			requireError(t, err, tc.want)
			if data != nil {
				t.Fatal("bad response returned object bytes")
			}
		})
	}
}

func clientOptions(t *testing.T, s object.Store) s3.Options {
	t.Helper()
	wrapper, ok := s.(store)
	if !ok {
		t.Fatal("missing validation")
	}
	backend, ok := wrapper.backend.(*remote)
	if !ok {
		t.Fatal("missing S3 backend")
	}
	return backend.client.Options()
}

func TestS3ClientLimits(t *testing.T) {
	cfg := testConfig()
	s, err := OpenS3(cfg)
	requireError(t, err, nil)
	opts := clientOptions(t, s)
	creds, err := opts.Credentials.Retrieve(t.Context())
	requireError(t, err, nil)
	if creds.AccessKeyID != cfg.AccessKey || creds.SecretAccessKey != cfg.SecretKey || creds.SessionToken != "" {
		t.Fatal("S3 does not use the configured static credentials")
	}
	if !opts.UsePathStyle {
		t.Fatal("S3 bucket was not configured in the URL path")
	}
	if _, silent := opts.Logger.(logging.Nop); !silent || opts.ClientLogMode != 0 {
		t.Fatal("S3 SDK logs enabled")
	}
	client, ok := opts.HTTPClient.(*http.Client)
	if !ok || client.Timeout <= 0 || client.Timeout > 30*time.Second {
		t.Fatal("missing S3 timeout")
	}
}

func TestS3EmptyNotFound(t *testing.T) {
	s := serve(t, testConfig(), func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	key := core.NewID()
	requireMissing(t, s, key)
	requireError(t, s.Delete(t.Context(), key), nil)
}

func TestS3TransportPinsOriginAndCapsErrorBody(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(make([]byte, 128<<10))
	}))
	defer server.Close()

	tr := &s3Transport{endpoint: testConfig().Endpoint, transport: &http.Transport{}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, server.URL, bytes.NewReader([]byte{1}))
	requireError(t, err, nil)
	resp, err := tr.RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
		t.Fatal("origin mismatch returned a response")
	}
	requireError(t, err, errRemote)
	if hits.Load() != 0 {
		t.Fatal("request reached a different origin")
	}

	tr.endpoint = server.URL
	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	requireError(t, err, nil)
	resp, err = tr.RoundTrip(req)
	requireError(t, err, nil)
	defer func() { _ = resp.Body.Close() }()
	n, err := io.Copy(io.Discard, resp.Body)
	requireError(t, err, nil)
	if n != 64<<10 || hits.Load() != 1 {
		t.Fatal("unexpected limit on S3 error response")
	}
}

func TestS3HTTPSDottedBucket(t *testing.T) {
	cfg := testConfig()
	cfg.Region, cfg.Bucket = "auto", "private.objects"
	key, content := core.NewID(), []byte("示例之旅")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.URL.Path != "/private.objects/"+key ||
			!strings.Contains(r.Header.Get("Authorization"), "/auto/s3/aws4_request") {
			t.Error("missing TLS, path-style bucket, or requested signing region")
		}
		_, _ = w.Write(content)
	}))
	defer server.Close()
	cfg.Endpoint = server.URL
	s, err := OpenS3(cfg)
	requireError(t, err, nil)
	client, ok := clientOptions(t, s).HTTPClient.(*http.Client)
	if !ok {
		t.Fatal("missing HTTP client")
	}
	tr, ok := client.Transport.(*s3Transport)
	if !ok {
		t.Fatal("missing S3 transport")
	}
	// Trust only this test server in this client's isolated transport.
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	tr.transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	requireContent(t, s, key, content)
}
