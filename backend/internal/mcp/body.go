package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

const (
	// BodyLimit bounds ordinary JSON-RPC requests, including batches.
	BodyLimit = 2 << 20
	// UploadBodyLimit allows the base64 expansion of a 20 MiB file.
	UploadBodyLimit = 28 << 20
)

// This runs after authentication, before the SDK reads any body. Unknown
// lengths get the ordinary budget first. Hold a slot through SDK decoding
// and the upload, not just while reading the network stream.
func boundedRequests(next http.Handler) http.Handler {
	large := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Body == nil {
			next.ServeHTTP(w, r)
			return
		}
		if r.ContentLength > UploadBodyLimit {
			server.WriteError(w, r, core.ErrTooLarge)
			return
		}
		var body bytes.Buffer
		if r.ContentLength <= BodyLimit {
			if err := readBody(&body, r.Body, BodyLimit); err != nil {
				server.WriteError(w, r, err)
				return
			}
		}
		if r.ContentLength > BodyLimit || body.Len() > BodyLimit {
			select {
			case large <- struct{}{}:
				defer func() { <-large }()
			default:
				w.Header().Set("Retry-After", "1")
				server.WriteError(w, r, &core.Error{Code: core.RateLimited})
				return
			}
			if err := readBody(&body, r.Body, UploadBodyLimit); err != nil {
				server.WriteError(w, r, err)
				return
			}
			if body.Len() > UploadBodyLimit || body.Len() > BodyLimit && !inlineUpload(body.Bytes()) {
				server.WriteError(w, r, core.ErrTooLarge)
				return
			}
		}
		r.Body = io.NopCloser(&body)
		next.ServeHTTP(w, r)
	})
}

func readBody(body *bytes.Buffer, r io.Reader, limit int) error {
	_, err := body.ReadFrom(io.LimitReader(r, int64(limit+1-body.Len())))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return core.ErrTooLarge
	}
	if err != nil {
		return core.Invalid("body")
	}
	return nil
}

type envelope struct {
	version, method, tool, id bool
	encoded                   int
}

// Only the single string at params.arguments.data_base64 gets extra
// space. Whitespace, request IDs, metadata and other arguments all count
// against the normal limit, even when the file is encoded with JSON escapes.
func inlineUpload(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var e envelope
	if !utf8.Valid(raw) || !e.scan(d, nil) || !e.version || !e.method || !e.tool || !e.id || e.encoded == 0 {
		return false
	}
	_, err := d.Token()
	return errors.Is(err, io.EOF) && len(raw)-e.encoded <= BodyLimit
}

// Walk tokens instead of unmarshaling into a struct, which merges duplicate
// keys, or a map, which can retain millions of unrelated input values.
func (e *envelope) scan(d *json.Decoder, path []string) bool {
	token, err := d.Token()
	if err != nil || len(path) > 32 || !e.accept(path, token) || d.InputOffset()-int64(e.encoded) > BodyLimit {
		return false
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return true
	}
	seen := make(map[string]bool)
	for d.More() {
		key := ""
		if token == json.Delim('{') {
			field, keyErr := d.Token()
			name, ok := field.(string)
			if keyErr != nil || !ok || seen[name] {
				return false
			}
			seen[name] = true
			key = name
		}
		if !e.scan(d, append(path, key)) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

func (e *envelope) accept(path []string, token json.Token) bool {
	switch {
	case len(path) == 0:
		return token == json.Delim('{')
	case len(path) == 1:
		switch path[0] {
		case "jsonrpc":
			e.version = token == "2.0"
		case "id":
			switch token.(type) {
			case string, json.Number:
				e.id = true
			}
		case "method":
			e.method = token == "tools/call"
		case "params":
			return token == json.Delim('{')
		default:
			return false
		}
	case len(path) == 2 && path[0] == "params":
		switch path[1] {
		case "name":
			name, _ := token.(string)
			e.tool = catalog.IsUpload(name)
		case "arguments":
			return token == json.Delim('{')
		case "_meta", "inputResponses", "requestState":
		default:
			return false
		}
	case slices.Equal(path, []string{"params", "arguments", "data_base64"}):
		data, _ := token.(string)
		e.encoded = len(data)
		padding := len(data) - len(strings.TrimRight(data, "="))
		return padding <= 2 && len(data)%4 == 0 && base64.StdEncoding.DecodedLen(len(data))-padding <= object.MaxFileBytes
	}
	return true
}
