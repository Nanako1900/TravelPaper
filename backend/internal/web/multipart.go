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
	typ, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	boundary := params["boundary"]
	if len(r.Header.Values("Content-Type")) != 1 || err != nil || typ != "multipart/form-data" || boundary == "" || len(boundary) > 70 {
		return in, core.Invalid("Content-Type")
	}
	stream := multipart.NewReader(r.Body, boundary)
	seen := map[string]bool{}
	for {
		p, partErr := stream.NextRawPart()
		if partErr == io.EOF {
			break
		}
		if partErr != nil {
			return in, uploadError(partErr)
		}
		if err = readPart(p, seen, photo, &in); err != nil {
			return in, err
		}
		if err = p.Close(); err != nil {
			return in, uploadError(err)
		}
	}
	// The multipart reader stops at its closing boundary. A chunked epilogue
	// must not evade the request limit or arrive after a successful commit.
	if _, err = io.Copy(io.Discard, r.Body); err != nil {
		return in, uploadError(err)
	}
	if len(in.Data) == 0 {
		return in, core.Invalid("file")
	}
	return in, nil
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
		in.Data, err = io.ReadAll(io.LimitReader(p, object.MaxFileBytes+1))
		if err != nil {
			return uploadError(err)
		}
		if len(in.Data) > object.MaxFileBytes {
			return core.ErrTooLarge
		}
		return nil
	}
	if name != "target" && name != "taken_at" && (!photo || name != "photo") {
		return core.Invalid("body")
	}
	const metadataLimit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(p, metadataLimit+1))
	if err != nil {
		return uploadError(err)
	}
	if len(data) > metadataLimit {
		return core.ErrTooLarge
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
