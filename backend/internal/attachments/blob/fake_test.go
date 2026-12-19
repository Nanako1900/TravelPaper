package blob

import (
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func testConfig() S3Config {
	return S3Config{
		Endpoint: "https://objects.example.invalid", Region: "us-east-1", Bucket: "objects",
		AccessKey: rand.Text(), SecretKey: rand.Text(),
	}
}

func serve(t *testing.T, cfg S3Config, handler http.HandlerFunc) object.Store {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	cfg.Endpoint = server.URL
	s, err := OpenS3(cfg)
	if err != nil {
		t.Fatal("failed to create S3 test client")
	}
	return s
}

// Exercise real SDK HTTP requests against a private loopback endpoint. The
// fake checks the signing metadata without ever logging a request or key.
func fakeBucket(t *testing.T) object.Store {
	cfg := testConfig()
	var mu sync.Mutex
	files := map[string][]byte{}
	return serve(t, cfg, func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		key, ok := strings.CutPrefix(r.URL.Path, "/"+cfg.Bucket+"/")
		if !ok || !core.ValidID(key) || !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential="+cfg.AccessKey+"/") ||
			!strings.Contains(auth, "/"+cfg.Region+"/s3/aws4_request") || !strings.Contains(auth, "Signature=") ||
			r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
			t.Error("expected a signed path-style request with a UUIDv7 key")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var upload []byte
		if r.Method == http.MethodPut {
			upload = receive(t, r)
		}
		mu.Lock()
		defer mu.Unlock()
		content, exists := files[key]
		switch r.Method {
		case http.MethodPut:
			if !exists || r.Header.Get("If-None-Match") != "*" {
				files[key] = upload
			} else {
				w.WriteHeader(http.StatusPreconditionFailed)
			}
		case http.MethodGet:
			if exists {
				_, _ = w.Write(content)
				return
			}
			missing(w)
		case http.MethodDelete:
			if !exists {
				missing(w)
				return
			}
			delete(files, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Error("unexpected S3 request method")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
}

func receive(t *testing.T, r *http.Request) []byte {
	t.Helper()
	if r.ContentLength < 0 || r.ContentLength > object.MaxObjectBytes {
		t.Error("invalid object upload size")
		return nil
	}
	data := make([]byte, r.ContentLength)
	if _, err := io.ReadFull(r.Body, data); err != nil {
		t.Error("incomplete upload")
		return nil
	}
	return data
}

func missing(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, "<Error><Code>NoSuchKey</Code></Error>")
}
