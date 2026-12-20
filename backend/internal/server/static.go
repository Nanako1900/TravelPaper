package server

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func checkIndex(root string) error {
	if root == "" {
		return nil
	}
	f, err := os.OpenInRoot(root, "index.html")
	if err != nil {
		return diagnostic.At("server", "open STATIC_DIR/index.html", err)
	}
	info, err := f.Stat()
	closeErr := f.Close()
	if err != nil || closeErr != nil || !info.Mode().IsRegular() {
		return diagnostic.At("server", "invalid STATIC_DIR/index.html", fs.ErrInvalid)
	}
	return nil
}

func staticFiles(root string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		name := strings.TrimPrefix(req.URL.Path, "/")
		if root == "" || reserved(name) || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
			WriteError(w, req, &core.Error{Code: core.NotFound})
			return
		}
		name = strings.TrimSuffix(name, "/")
		if name == "" {
			name = "index.html"
		}
		if !fs.ValidPath(name) || strings.Contains("/"+name, "/.") || strings.Contains(name, "\\") {
			WriteError(w, req, &core.Error{Code: core.NotFound})
			return
		}
		if tryFile(root, name, w, req) {
			return
		}
		if path.Ext(name) == "" && tryFile(root, "index.html", w, req) {
			return
		}
		WriteError(w, req, &core.Error{Code: core.NotFound})
	}
}

func reserved(name string) bool {
	first, _, _ := strings.Cut(name, "/")
	switch first {
	case "api", "auth", "oauth", "mcp", ".well-known":
		return true
	}
	return false
}

func tryFile(root, name string, w http.ResponseWriter, req *http.Request) bool {
	f, err := os.OpenInRoot(root, name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		WriteError(w, req, &core.Error{Code: core.NotFound})
		return true
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			diagnostic.Failure(Logger(req), "close static file", diagnostic.At("server", "close static file", closeErr))
		}
	}()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, req, name, info.ModTime(), f)
	return true
}
