//go:build integration

package contract_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/blob"
)

const b8Trip = `{"title":"示例之旅","start_date":"2099-01-01","end_date":"2099-01-05","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY"}`

type b8Site struct {
	*site
	who          browser
	book, member string
}

func b8Book(t *testing.T) *b8Site {
	t.Helper()
	s := devSite(t)
	who := s.login(t, "阿树")
	book := s.call(t, who, "createBook", "", b8Trip, 201)
	return &b8Site{s, who, textField(t, book.body, "id"), textField(t, book.body, "me")}
}

func b8Input(data []byte, filename string, extra object) object {
	sum := sha256.Sum256(data)
	fields := object{"filename": filename, "size": len(data), "sha256": hex.EncodeToString(sum[:])}
	maps.Copy(fields, extra)
	return fields
}

func (s *b8Site) register(t *testing.T, data []byte, name string, extra object) string {
	t.Helper()
	r := s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, b8Input(data, name, extra)), 201)
	wantFields(t, r.body, object{"state": "uploading", "version": 1, "filename": name, "size": len(data), "uploaded_by_member_id": s.member})
	return s.book + "/" + textField(t, r.body, "id")
}

func (s *b8Site) put(t *testing.T, path string, data []byte, preview bool, status int) reply {
	t.Helper()
	op, media := "uploadAlbumContent", "application/octet-stream"
	if preview {
		op, media = "uploadAlbumPreview", "image/jpeg"
	}
	req := s.request(t, s.who, op, path, "", "Content-Type", media)
	req.Body = io.NopCloser(bytes.NewReader(data))
	req.ContentLength = int64(len(data))
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, req)
	return s.check(t, op, w, status)
}

func (s *b8Site) upload(t *testing.T, data []byte, name string, extra object) string {
	t.Helper()
	path := s.register(t, data, name, extra)
	s.put(t, path, data, false, 204)
	r := s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
	wantFields(t, r.body, object{"state": "ready", "preview": "pending", "needs_client_preview": false, "version": 2})
	return path
}

func (s *b8Site) get(t *testing.T, op, path string, status int, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := s.request(t, s.who, op, path, "", headers...)
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, req)
	s.check(t, op, w, status)
	return w
}

func (s *b8Site) process(t *testing.T) {
	t.Helper()
	ok, err := s.files.Album.Process(t.Context())
	if err != nil || !ok {
		t.Fatalf("preview work = %v, error %T", ok, err)
	}
}

func b8ID(path string) string {
	_, id, _ := strings.Cut(path, "/")
	return id
}

// Exercise the production SDK and the private bucket layout, including
// real byte ranges. Credentials are randomly generated for each server.
func b8S3(t *testing.T) album.Files {
	t.Helper()
	var mu sync.Mutex
	objects := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/example/album/") || r.Header.Get("Authorization") == "" {
			t.Error("unsigned or unexpected album request")
			w.WriteHeader(403)
			return
		}
		key := r.URL.Path
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "PUT":
			data, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
			if err != nil || int64(len(data)) != r.ContentLength {
				w.WriteHeader(400)
				return
			}
			objects[key] = data
		case "DELETE":
			delete(objects, key)
			w.WriteHeader(204)
		case "GET":
			data, ok := objects[key]
			if !ok {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(404)
				_, _ = io.WriteString(w, "<Error><Code>NoSuchKey</Code></Error>")
				return
			}
			if v := r.Header.Get("Range"); v != "" {
				var from, to int
				if _, e := fmt.Sscanf(v, "bytes=%d-%d", &from, &to); e != nil || from < 0 || to >= len(data) || from > to {
					w.WriteHeader(416)
					return
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(data)))
				w.WriteHeader(206)
				data = data[from : to+1]
			}
			_, _ = w.Write(data)
		default:
			w.WriteHeader(405)
		}
	}))
	t.Cleanup(srv.Close)
	store, err := blob.OpenS3(blob.S3Config{Bucket: "example", Region: "local", AccessKey: rand.Text(), SecretKey: rand.Text(), Endpoint: srv.URL})
	if err != nil {
		t.Fatal("could not initialize isolated storage")
	}
	files, ok := store.(album.Files)
	if !ok {
		t.Fatal("S3 lacks album streams")
	}
	return files
}
