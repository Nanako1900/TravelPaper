package attachments

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/fetch"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/media"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Service separates the short book transactions from reading a request,
// fetching an external file, decoding it and contacting private storage.
type Service struct {
	engine   *changes.Engine
	store    object.Store
	registry object.Registry
	log      *slog.Logger
	uploads  chan struct{}
	remote   func(context.Context, string) ([]byte, string, error)
}

// New uses the engine's durable file registry. Configure the underlying store
// once at startup, and share the resulting service with both entry points.
func New(e *changes.Engine, store object.Store, log *slog.Logger) *Service {
	return &Service{engine: e, store: store, registry: e.FileRegistry(), log: log, uploads: make(chan struct{}, 3), remote: fetch.Get}
}

func (s *Service) authorize(ctx context.Context, req changes.Request, in *Upload) error {
	return s.engine.Read(ctx, req.Actor, req.BookID, func(v *changes.View) error {
		access := core.Access{BookID: v.BookID, Write: true, Archived: v.Book().Data.Bool("archived")}
		// Both cookie and bearer retries must still have write access.
		// Defer only the archive decision to Execute's exact replay check,
		// never the separate check immediately before an external fetch.
		access.UndoArchive = in == nil && req.IdempotencyKey != ""
		if _, err := core.Authorize(v.Actor, access, v.List("member")); err != nil {
			return err
		}
		if in != nil {
			_, _, err := destination(v, in.Target, in.Photo, "")
			return err
		}
		return nil
	})
}

// Upload checks membership before reading the stream. Execute repeats all
// authoritative checks after external I/O under the book's write lock.
func (s *Service) Upload(ctx context.Context, req changes.Request, photo bool, read func() (Upload, error)) (changes.Result, error) {
	if err := s.authorize(ctx, req, nil); err != nil {
		return changes.Result{}, err
	}
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return changes.Result{}, &core.Error{Code: core.RateLimited}
	}
	in, err := read()
	if err != nil {
		return changes.Result{}, err
	}
	file, err := s.prepare(ctx, req, photo, in)
	if err != nil {
		return changes.Result{}, err
	}
	return s.commitUploads(ctx, req, map[string]preparedUpload{file.cmd.ObjectKey: file}, func() (changes.Result, error) {
		return s.engine.Execute(ctx, req, file.cmd)
	})
}

type preparedUpload struct {
	cmd changes.Command
	raw []byte
}

func (s *Service) prepare(ctx context.Context, req changes.Request, photo bool, in Upload) (preparedUpload, error) {
	cmd := changes.Command{Name: "uploadAttachment", Input: core.Data{"filename": in.Filename}}
	if in.TakenAt != "" {
		cmd.Input["taken_at"] = in.TakenAt
	}
	if err := displayInfo(cmd.Input); err != nil {
		return preparedUpload{}, err
	}
	if photo {
		if !validCreditInput(in.Photo) {
			return preparedUpload{}, core.Invalid("photo")
		}
		if in.Target == nil {
			return preparedUpload{}, core.Invalid("target")
		}
		cmd.Name = "addPhoto"
		cmd.Input["photo"] = in.Photo
	} else if in.Photo != nil {
		return preparedUpload{}, core.Invalid("photo")
	}
	if in.Target != nil {
		cmd.Input["target"] = in.Target
	}
	if s.registry == nil || s.store == nil {
		return preparedUpload{}, diagnostic.At("attachments", "configure upload", fs.ErrInvalid)
	}
	f, err := s.process(ctx, req, photo, in)
	if err != nil {
		return preparedUpload{}, err
	}
	raw, digest, err := object.Pack(f)
	if err != nil {
		return preparedUpload{}, diagnostic.At("attachments", "pack upload", err)
	}
	cmd.ObjectKey = core.NewID()
	cmd.Input["mime"], cmd.Input["size"], cmd.Input["_digest"] = f.MIME, len(f.Content), digest
	cmd.ObjectChecks = make(map[string]bool)
	return preparedUpload{cmd: cmd, raw: raw}, nil
}

// The engine requests one object at a time, after checking its target.
// A retry replays every command against a fresh, authorized book image.
// Any unadopted reservation is released, including on late batch failure.
func (s *Service) commitUploads(ctx context.Context, req changes.Request, uploads map[string]preparedUpload, apply func() (changes.Result, error)) (changes.Result, error) {
	for {
		result, err := apply()
		var need *changes.NeedObject
		if !errors.As(err, &need) {
			return result, diagnostic.At("attachments", "commit upload", err)
		}
		file, ok := uploads[need.UploadKey]
		if !ok {
			return changes.Result{}, diagnostic.At("attachments", "resolve upload", fs.ErrInvalid)
		}
		cmd, raw := file.cmd, file.raw
		if need.Key != cmd.ObjectKey {
			ok, verifyErr := s.matches(ctx, need.Key, raw)
			if verifyErr != nil {
				return changes.Result{}, verifyErr
			}
			cmd.ObjectChecks[need.Key] = ok
			continue
		}
		if err = s.registry.Stage(ctx, req.BookID, cmd.ObjectKey, cmd.Input.String("_digest"), time.Now().UTC()); err != nil {
			return changes.Result{}, diagnostic.At("attachments", "reserve upload", err)
		}
		defer s.finish(ctx, cmd.ObjectKey)
		put, cancel := context.WithTimeout(ctx, 30*time.Second)
		err = s.store.Put(put, cmd.ObjectKey, raw)
		cancel()
		if err != nil {
			return changes.Result{}, diagnostic.At("attachments", "store upload", err)
		}
		cmd.ObjectChecks[cmd.ObjectKey] = true
	}
}

// Never infer that the bytes survived from a matching database digest.
// An older immutable object may be missing or damaged. Keep its references
// untouched and adopt a separate healthy object for the new upload.
func (s *Service) matches(ctx context.Context, key string, raw []byte) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	existing, err := s.store.Get(ctx, key)
	if err == nil {
		if bytes.Equal(existing, raw) {
			return true, nil
		}
		err = fs.ErrInvalid
	}
	cause := diagnostic.At("attachments", "verify duplicate", err)
	if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrInvalid) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, cause
	}
	diagnostic.Failure(s.log, "skip damaged duplicate", cause)
	return false, nil
}

func (s *Service) process(ctx context.Context, req changes.Request, photo bool, in Upload) (object.File, error) {
	if in.Remote != "" {
		if req.Actor.Via != core.MCP || in.Data != nil || photo && in.Remote != in.Photo.String("source_url") {
			return object.File{}, core.Invalid("source_url")
		}
		// Check the destination before making any outbound request. An MCP
		// client cannot use an unrelated book or an invisible receipt to fetch.
		if err := s.authorize(ctx, req, &in); err != nil {
			return object.File{}, err
		}
		data, declared, err := s.remote(ctx, in.Remote)
		if errors.Is(err, fetch.ErrTooLarge) {
			return object.File{}, core.ErrTooLarge
		}
		if err != nil {
			return object.File{}, err
		}
		if declared != "" && declared != "application/octet-stream" && declared != http.DetectContentType(data) {
			return object.File{}, core.Invalid("mime")
		}
		in.Data = data
	}
	f, err := media.Process(ctx, in.Data, in.Declared, photo)
	if errors.Is(err, media.ErrTooLarge) {
		return object.File{}, core.ErrTooLarge
	}
	return f, diagnostic.At("attachments", "process upload", err)
}

func (s *Service) finish(parent context.Context, key string) {
	// Client disconnects must not cancel cleanup. On a committed upload a
	// failed cleanup only needs a retry by Sweep, never a second business write.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 30*time.Second)
	defer cancel()
	if err := s.registry.Finish(ctx, key, s.store.Delete); err != nil {
		diagnostic.Failure(s.log, "finish upload", diagnostic.At("attachments", "release upload", err))
	}
}

// Load checks the current identity and file destination before reading any
// storage object. Public metadata and bytes come from the same reference.
func (s *Service) Load(ctx context.Context, actor core.Actor, bookID, id string) (core.Data, object.File, error) {
	var row core.Record
	var info core.Data
	err := s.engine.Read(ctx, actor, bookID, func(v *changes.View) error {
		var err error
		row, err = Read(v, id)
		if err == nil {
			info = v.Render(row)
		}
		return err
	})
	if err != nil {
		return nil, object.File{}, err
	}
	f, err := s.Open(ctx, row)
	if err != nil {
		return nil, object.File{}, err
	}
	return info, f, nil
}

// Open verifies the object referenced by an already authorized record.
// It never accepts file keys or a digest as external request parameters.
func (s *Service) Open(ctx context.Context, row core.Record) (object.File, error) {
	key := row.Data.String("_object")
	if s.store == nil || row.Kind != "attachment" || row.DeletedAt != nil || !core.ValidID(key) {
		return object.File{}, diagnostic.At("attachments", "check file reference", fs.ErrInvalid)
	}
	raw, err := s.store.Get(ctx, key)
	if err != nil {
		return object.File{}, diagnostic.At("attachments", "load file", err)
	}
	f, err := object.Unpack(raw, row.Data.String("_digest"))
	size, valid := core.Int64(row.Data["size"])
	if err != nil || !valid || size != int64(len(f.Content)) || f.MIME != row.Data.String("mime") {
		return object.File{}, diagnostic.At("attachments", "verify file", fs.ErrInvalid)
	}
	return f, nil
}
