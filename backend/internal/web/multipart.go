package web

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func multipartUpload(r *http.Request, photo bool) (attachments.Upload, error) {
	var in attachments.Upload
	err := readMultipart(r, func(p *multipart.Part, seen map[string]bool) error { return readPart(p, seen, photo, &in) })
	if err == nil && len(in.Data) == 0 {
		err = core.Invalid("file")
	}
	return in, err
}

func readMultipart(r *http.Request, part func(*multipart.Part, map[string]bool) error) error {
	typ, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	boundary := params["boundary"]
	if len(r.Header.Values("Content-Type")) != 1 || err != nil || typ != "multipart/form-data" || boundary == "" || len(boundary) > 70 {
		return core.Invalid("Content-Type")
	}
	stream := multipart.NewReader(r.Body, boundary)
	seen := map[string]bool{}
	for {
		p, partErr := stream.NextRawPart()
		if partErr == io.EOF {
			break
		}
		if partErr != nil {
			return uploadError(partErr)
		}
		if err = part(p, seen); err != nil {
			return err
		}
		if err = p.Close(); err != nil {
			return uploadError(err)
		}
	}
	// The multipart reader stops at its closing boundary. A chunked epilogue
	// must not evade the request limit or arrive after a successful commit.
	if _, err = io.Copy(io.Discard, r.Body); err != nil {
		return uploadError(err)
	}
	return nil
}

func uploadError(err error) error {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return core.ErrTooLarge
	}
	return core.Invalid("body")
}

func readPart(p *multipart.Part, seen map[string]bool, photo bool, in *attachments.Upload) error {
	disposition, params, err := mime.ParseMediaType(p.Header.Get("Content-Disposition"))
	if err != nil || disposition != "form-data" || len(p.Header.Values("Content-Disposition")) != 1 ||
		len(p.Header.Values("Content-Type")) > 1 || len(p.Header.Values("Content-Transfer-Encoding")) != 0 {
		return core.Invalid("body")
	}
	name := params["name"]
	if seen[name] {
		return core.Invalid("body")
	}
	seen[name] = true
	limit := 64 << 10
	if name == "file" {
		// Do not use Part.FileName: it silently discards directory components.
		in.Filename = params["filename"]
		if in.Filename == "" {
			return core.Invalid("filename")
		}
		in.Declared = p.Header.Get("Content-Type")
		if in.Declared == "" && len(p.Header.Values("Content-Type")) != 0 {
			return core.Invalid("mime")
		}
		limit = object.MaxFileBytes
	} else if name != "target" && name != "taken_at" && (!photo || name != "photo") {
		return core.Invalid("body")
	}
	data, err := io.ReadAll(io.LimitReader(p, int64(limit)+1))
	if err != nil {
		return uploadError(err)
	}
	if len(data) > limit {
		return core.ErrTooLarge
	}
	if name == "file" {
		in.Data = data
		return nil
	}
	typ, _, parseErr := mime.ParseMediaType(p.Header.Get("Content-Type"))
	if name == "taken_at" {
		if len(data) == 0 || len(p.Header.Values("Content-Type")) != 0 && (parseErr != nil || typ != "text/plain") {
			return core.Invalid(name)
		}
		in.TakenAt = string(data)
		return nil
	}
	if parseErr != nil || typ != "application/json" {
		return core.Invalid(name)
	}
	d, err := fields.DecodeObject(data)
	if err != nil {
		return core.Invalid(name)
	}
	if name == "target" {
		in.Target = d
	} else {
		in.Photo = d
	}
	return nil
}
