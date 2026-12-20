package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func liveServer(t *testing.T, s *http.Server) *httptest.Server {
	t.Helper()
	ts := httptest.NewUnstartedServer(nil)
	ts.Config = s
	ts.Start()
	t.Cleanup(ts.Close)
	ts.Client().Timeout = 5 * time.Second
	return ts
}

func getLive(t *testing.T, ts *httptest.Server, path, byteRange string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestRawFileDownloadOverHTTP(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("GET", "/files/{token}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.PathValue("token") != private {
				t.Error("missing path value")
			}
			w.Header().Set("Content-Disposition", `attachment; filename="example.txt"`)
			w.Header().Set(requestIDHeader, private)
			w.Header()["x-request-id"] = []string{private}
			http.ServeContent(w, r, "example.txt", time.Time{}, strings.NewReader("雾川星原"))
		}), Limits{})
	})
	ts := liveServer(t, s)
	resp := getLive(t, ts, "/files/"+private, "bytes=0-5")
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 206 || string(body) != "雾川" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename="example.txt"` ||
		resp.Header.Get("Content-Range") != "bytes 0-5/12" {
		t.Fatalf("unexpected range response, status %d, length %d, error %v", resp.StatusCode, len(body), err)
	}
	ts.Close()
	id := resp.Header.Get(requestIDHeader)
	if id == "" || len(resp.Header.Values(requestIDHeader)) != 1 || strings.Contains(logs.String()+id, private) {
		t.Fatal("request ID was missing, replaced, or private path reached the log")
	}
	checkLogLines(t, logs, id, 206, []string{"access"})
}

func TestRawResponseControllerFlushOverHTTP(t *testing.T) {
	resume := make(chan struct{})
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("GET", "/stream", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			Logger(r).Info("stream")
			if _, err := io.WriteString(w, "雾川\n"); err != nil {
				t.Error(err)
				return
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Error(err)
				return
			}
			select {
			case <-resume:
				if _, err := io.WriteString(w, "星原"); err != nil {
					t.Error(err)
				}
			case <-r.Context().Done():
			}
		}), Limits{WriteTimeout: -1})
	})
	ts := liveServer(t, s)
	resp := getLive(t, ts, "/stream", "")
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	reader := bufio.NewReader(resp.Body)
	first, err := reader.ReadString('\n')
	if err != nil || first != "雾川\n" || resp.StatusCode != 200 {
		t.Fatalf("expected the first chunk before releasing the handler, status %d, error %v", resp.StatusCode, err)
	}
	close(resume)
	last, err := io.ReadAll(reader)
	if err != nil || string(last) != "星原" {
		t.Fatalf("missing last chunk, error %v", err)
	}
	ts.Close()
	checkLogLines(t, logs, resp.Header.Get(requestIDHeader), 200, []string{"stream", "access"})
}

func TestRawPanicAfterHeaderFlushAbortsIncompleteStream(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("GET", "/stream", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Error(err)
				return
			}
			panic(private)
		}), Limits{})
	})
	ts := liveServer(t, s)
	resp := getLive(t, ts, "/stream", "")
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !errors.Is(err, io.ErrUnexpectedEOF) || len(body) != 0 {
		t.Fatalf("expected aborted 200 stream, got status %d, length %d, error %v", resp.StatusCode, len(body), err)
	}
	ts.Close()
	if strings.Contains(logs.String(), private) {
		t.Fatal("private panic in logs")
	}
	checkLogLines(t, logs, resp.Header.Get(requestIDHeader), 200, []string{"handler panic", "access"})
}

func TestRawPanicDiscardsUncommittedHeaders(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("GET", "/files", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", private)
			w.Header().Set("Content-Length", "1")
			panic(private)
		}), Limits{})
	})
	w := request(s, "GET", "/files")
	checkJSON(t, w, 500, `{"error":{"code":"internal","message":"internal error","details":{}}}`)
	if w.Header().Get("Content-Length") != "" || strings.Contains(fmt.Sprint(w.Header())+logs.String(), private) {
		t.Fatal("raw headers were committed or panic data leaked")
	}
	checkLogLines(t, logs, w.Header().Get(requestIDHeader), 500, []string{"handler panic", "operation failed", "access"})
}

func TestRawAndJSONFailureKeepSafeModuleAndStep(t *testing.T) {
	private := rand.Text()
	const pattern = "/api/v1/test/{token}"
	failure := diagnostic.At("changes", "read member", fmt.Errorf("%s: %w", private, context.DeadlineExceeded))
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("POST", pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// A nested handler can replace Pattern. Only log our registration.
			r.Pattern = r.URL.Path
			WriteError(w, r, failure)
		}), Limits{})
		routes.HandleWithLimits("PUT", pattern, func(*http.Request) (Result, error) {
			return Result{}, failure
		}, Limits{})
	})
	for _, method := range []string{"POST", "PUT"} {
		t.Run(method, func(t *testing.T) {
			logs.Reset()
			r := httptest.NewRequestWithContext(t.Context(), method, "/api/v1/test/"+private+"?key="+private, strings.NewReader(private))
			r.Header.Set("Authorization", "Bearer "+private)
			r.Header.Set("Cookie", "session="+private)
			w := httptest.NewRecorder()
			s.Handler.ServeHTTP(w, r)
			checkJSON(t, w, 500, `{"error":{"code":"internal","message":"internal error","details":{}}}`)
			checkFailure(t, logs, w, pattern, "changes", "read member", "deadline exceeded", private)
		})
	}
}

func checkFailure(t *testing.T, logs *bytes.Buffer, w *httptest.ResponseRecorder, pattern, module, step, reason, private string) {
	t.Helper()
	if strings.Contains(logs.String()+w.Body.String()+fmt.Sprint(w.Header()), private) {
		t.Fatal("private value in diagnostic or response")
	}
	id := w.Header().Get(requestIDHeader)
	checkLogLines(t, logs, id, 500, []string{"operation failed", "access"})
	var fields map[string]any
	if err := json.NewDecoder(logs).Decode(&fields); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"module": module, "step": step, "route": pattern, "reason": reason} {
		if fields[key] != want {
			t.Errorf("%s = %v, want %s", key, fields[key], want)
		}
	}
}

func TestRawErrorAndMixedMethodDispatch(t *testing.T) {
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("GET", "/files", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, diagnostic.At("changes", "read member", &core.Error{Code: core.Forbidden}))
		}), Limits{})
		routes.Handle("POST", "/files", healthy)
		routes.HandleRaw("HEAD", "/files", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Del(requestIDHeader)
		}), Limits{})
	})
	w := request(s, "GET", "/files")
	checkJSON(t, w, 403, `{"error":{"code":"forbidden","message":"forbidden","details":{}}}`)
	checkLogLines(t, logs, w.Header().Get(requestIDHeader), 403, []string{"access"})
	logs.Reset()
	w = request(s, "HEAD", "/files")
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get(requestIDHeader) == "" {
		t.Fatal("empty raw response missing status or request ID")
	}
	checkLogLines(t, logs, w.Header().Get(requestIDHeader), 200, []string{"access"})
	w = request(s, "DELETE", "/files")
	checkJSON(t, w, 405, `{"error":{"code":"method_not_allowed","message":"method not allowed","details":{}}}`)
	if w.Header().Get("Allow") != "GET, HEAD, POST" {
		t.Errorf("Allow = %q, want GET, HEAD, POST", w.Header().Get("Allow"))
	}
}

func TestUnmatchedRoutesLogOnlyReservedPrefixes(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", nil)
	for _, prefix := range []string{"/api", "/auth", "/oauth", "/mcp", "/.well-known", "/apiary", ""} {
		t.Run(prefix, func(t *testing.T) {
			logs.Reset()
			w := request(s, "GET", prefix+"/"+private+"?key="+private)
			checkJSON(t, w, 404, `{"error":{"code":"not_found","message":"not found","details":{}}}`)
			checkLogLines(t, logs, w.Header().Get(requestIDHeader), 404, []string{"access"})
			if strings.Contains(logs.String(), private) {
				t.Fatal("unmatched route exposed a private path component or query")
			}
			var fields map[string]any
			if err := json.Unmarshal(logs.Bytes(), &fields); err != nil {
				t.Fatal(err)
			}
			want := prefix + "/{...}"
			if prefix == "" || prefix == "/apiary" {
				want = "/"
			}
			if fields["route"] != want {
				t.Errorf("route = %v, want %s", fields["route"], want)
			}
		})
	}
}
