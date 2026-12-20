package web

import (
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) attachmentRoutes(r *server.Routes) {
	const path = bookPath + "/attachments/{attachment_id}"
	upload := server.Limits{MaxBody: object.MaxFileBytes + (64 << 10), StreamBody: true, ReadTimeout: 2 * time.Minute, WriteTimeout: 4 * time.Minute}
	r.HandleWithLimits("POST", bookPath+"/attachments", a.upload(false), upload)
	r.HandleWithLimits("POST", bookPath+"/photos", a.upload(true), upload)
	r.Handle("GET", bookPath+"/inbox", a.read(func(v *changes.View, r *http.Request) (core.Data, error) {
		return page(r, attachments.Inbox(v), rowID)
	}))
	r.Handle("GET", path, a.read(func(v *changes.View, r *http.Request) (core.Data, error) {
		file, err := attachments.Read(v, r.PathValue("attachment_id"))
		if err != nil {
			return nil, err
		}
		return v.Render(file), nil
	}))
	r.Handle("POST", path+"/file", a.write("fileAttachment", "attachment_id", matchRequired, requiredObject))
	r.Handle("DELETE", path, a.write("deleteAttachment", "attachment_id", matchRequired, optionalObject))
	download := server.Limits{WriteTimeout: 2 * time.Minute}
	r.HandleRaw("GET", path+"/content", a.fileBytes(false), download)
	r.HandleRaw("GET", path+"/thumb", a.fileBytes(true), download)
}

func (a API) upload(photo bool) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		p, err := a.principal(r)
		if err != nil {
			return server.Result{}, err
		}
		req, _, err := commandHeaders(r, p.Actor, "", "", noMatch)
		if err != nil {
			return server.Result{}, err
		}
		if a.Files == nil {
			return server.Result{}, diagnostic.At("attachments", "configure transfer", fs.ErrInvalid)
		}
		res, err := a.Files.Upload(r.Context(), req, photo, func() (attachments.Upload, error) {
			return multipartUpload(r, photo)
		})
		return response(res), err
	}
}

func (a API) fileBytes(thumb bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := a.principal(r)
		if err != nil {
			server.WriteError(w, r, err)
			return
		}
		if a.Files == nil {
			server.WriteError(w, r, diagnostic.At("attachments", "configure transfer", fs.ErrInvalid))
			return
		}
		_, file, err := a.Files.Load(r.Context(), p.Actor, r.PathValue("book_id"), r.PathValue("attachment_id"))
		if err != nil {
			server.WriteError(w, r, err)
			return
		}
		serveFile(w, r, file, thumb)
	})
}

// The caller authorizes each GET and HEAD. A stored filename is user data
// for the metadata response only, never part of any HTTP header.
func serveFile(w http.ResponseWriter, r *http.Request, file object.File, thumb bool) {
	typ, data := file.MIME, file.Content
	if thumb {
		typ, data = "image/jpeg", file.Thumb
	}
	var disposition string
	switch {
	case thumb:
		disposition = `inline; filename="thumb.jpg"`
	case typ == "image/jpeg":
		disposition = `inline; filename="image.jpg"`
	case typ == "image/png":
		disposition = `inline; filename="image.png"`
	case typ == "application/pdf":
		disposition = `attachment; filename="document.pdf"`
	default:
		server.WriteError(w, r, diagnostic.At("attachments", "select file type", fs.ErrInvalid))
		return
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Content-Disposition", disposition)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		if _, err := w.Write(data); err != nil {
			diagnostic.Failure(server.Logger(r), "write response", diagnostic.At("attachments", "write file", err))
		}
	}
}
