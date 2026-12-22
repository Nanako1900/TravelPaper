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

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/fetch"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/media"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Service separates the short book transactions from reading a request,
// fetching an external file, decoding it and contacting private storage.
type Service struct {
	disk     *capacity.Disk
	Album    *album.Service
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
	streams, _ := store.(album.Files)
	return &Service{Album: album.New(e.AlbumRepository(), streams), engine: e, store: store, registry: e.FileRegistry(), log: log, uploads: make(chan struct{}, 3), remote: fetch.Get}
}

// SetLocalSpace shares local headroom between all upload paths. Configure
// only during startup, before registering the service with HTTP or MCP.
func (s *Service) SetLocalSpace(path string, minimum int64) {
	s.disk = capacity.Local(path, minimum)
	s.Album.Disk = s.disk
}

func (s *Service) beginUpload(ctx context.Context, req changes.Request) error {
	err := s.engine.Read(ctx, req.Actor, req.BookID, func(v *changes.View) error {
		access := core.Access{BookID: v.BookID, Write: true, Archived: v.Book().Data.Bool("archived")}
		// Both cookie and bearer retries must still have write access.
		// Defer only the archive decision to Execute's exact replay check,
		// never the separate check immediately before an external fetch.
		access.UndoArchive = req.IdempotencyKey != ""
		_, err := core.Authorize(v.Actor, access, v.List("member"))
		return err
	})
	if err != nil {
		return err
	}
	select {
	case s.uploads <- struct{}{}:
		return nil
	default:
		return &core.Error{Code: core.RateLimited}
	}
}

// Upload checks membership before reading the stream. Execute repeats all
// authoritative checks after external I/O under the book's write lock.
func (s *Service) Upload(ctx context.Context, req changes.Request, photo bool, read func() (Upload, error)) (changes.Result, error) {
	if err := s.beginUpload(ctx, req); err != nil {
		return changes.Result{}, err
	}
	defer func() { <-s.uploads }()
	in, err := read()
	if err != nil {
		return changes.Result{}, err
	}
	cmd, err := s.uploadCommand(req, photo, in)
	if err != nil {
		return changes.Result{}, err
	}
	if in.Remote != "" {
		check := s.engine.UploadPreflight(req, []changes.Command{cmd}, "", previewUpload)
		if err = check(ctx); err != nil {
			return changes.Result{}, err
		}
	}
	file, err := s.prepare(ctx, cmd, in)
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

func (s *Service) uploadCommand(req changes.Request, photo bool, in Upload) (changes.Command, error) {
	cmd := changes.Command{Name: "uploadAttachment", Input: core.Data{"filename": in.Filename}}
	if in.TakenAt != "" {
		cmd.Input["taken_at"] = in.TakenAt
	}
	if err := displayInfo(cmd.Input); err != nil {
		return changes.Command{}, err
	}
	if photo {
		if !validCreditInput(in.Photo) {
			return changes.Command{}, core.Invalid("photo")
		}
		// An own photo can be published. A URL on it is attribution only.
		if in.Remote != "" && in.Photo.String("origin") == "own" {
			return changes.Command{}, core.Invalid("source_url")
		}
		if in.Target == nil {
			return changes.Command{}, core.Invalid("target")
		}
		cmd.Name = "addPhoto"
		if in.albumID != "" {
			cmd.Name = "useAlbumPhoto"
			cmd.Target = in.albumID
			cmd.Version = in.coverVersion
		}
		cmd.Input["photo"] = in.Photo
	} else if in.Photo != nil {
		return changes.Command{}, core.Invalid("photo")
	}
	if in.Target != nil {
		cmd.Input["target"] = in.Target
	}
	if in.Remote != "" && (req.Actor.Via != core.MCP || in.Data != nil || photo && in.Remote != in.Photo.String("source_url")) {
		return changes.Command{}, core.Invalid("source_url")
	}
	if s.registry == nil || s.store == nil {
		return changes.Command{}, diagnostic.At("attachments", "configure upload", fs.ErrInvalid)
	}
	return cmd, nil
}

// Only the throwaway editor sees this reservation. Later commands must
// see it for per-target limits, photo restrictions and target deletions.
func previewUpload(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	target, photo := core.Object(cmd.Input["target"]), core.Object(cmd.Input["photo"])
	if cmd.Name == "addPhoto" {
		photo = creditAtUpload(ed.View, photo)
		if !validStoredCredit(photo) {
			return changes.Result{}, core.Invalid("photo")
		}
	}
	role, owner, err := destination(ed.View, target, photo, "")
	if err != nil {
		return changes.Result{}, err
	}
	_, err = ed.Create("attachment", "", core.Data{"role": role, "target": target,
		"visibility": visibility(owner), "photo": photo}, owner)
	return changes.Result{}, err
}

func (s *Service) prepare(ctx context.Context, cmd changes.Command, in Upload) (preparedUpload, error) {
	f, err := s.process(ctx, cmd.Name == "addPhoto", in)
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
	var staged []string
	defer func() { s.finish(ctx, staged) }()
	for {
		if err := ctx.Err(); err != nil {
			return changes.Result{}, diagnostic.At("attachments", "commit upload", err)
		}
		result, applyErr := apply()
		var need *changes.NeedObject
		if !errors.As(applyErr, &need) {
			return result, diagnostic.At("attachments", "commit upload", applyErr)
		}
		file, ok := uploads[need.UploadKey]
		if !ok {
			return changes.Result{}, changes.KeepOperation(applyErr, diagnostic.At("attachments", "resolve upload", fs.ErrInvalid))
		}
		cmd, raw := file.cmd, file.raw
		release, spaceErr := s.disk.Reserve(int64(len(raw)))
		if spaceErr != nil {
			return changes.Result{}, changes.KeepOperation(applyErr, spaceErr)
		}
		if need.Key != cmd.ObjectKey {
			release()
			ok, verifyErr := s.matches(ctx, need.Key, raw)
			if verifyErr != nil {
				return changes.Result{}, changes.KeepOperation(applyErr, verifyErr)
			}
			cmd.ObjectChecks[need.Key] = ok
			continue
		}
		if err := s.registry.Stage(ctx, req.BookID, cmd.ObjectKey, cmd.Input.String("_digest"), time.Now().UTC()); err != nil {
			release()
			return changes.Result{}, changes.KeepOperation(applyErr, diagnostic.At("attachments", "reserve upload", err))
		}
		staged = append(staged, cmd.ObjectKey)
		put, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := s.store.Put(put, cmd.ObjectKey, raw)
		cancel()
		release()
		if err != nil {
			return changes.Result{}, changes.KeepOperation(applyErr, diagnostic.At("attachments", "store upload", err))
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

func (s *Service) process(ctx context.Context, photo bool, in Upload) (object.File, error) {
	if in.Remote != "" {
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

func (s *Service) finish(parent context.Context, keys []string) {
	if len(keys) == 0 {
		return
	}
	// One budget for the whole request, even after a disconnect. Sweep
	// retries leftover reservations without replaying the business write.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 20*time.Second)
	defer cancel()
	for _, key := range keys {
		if err := s.registry.Finish(ctx, key, s.store.Delete); err != nil {
			diagnostic.Failure(s.log, "finish upload", diagnostic.At("attachments", "release upload", err))
		}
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
	release, err := acquireFile(ctx)
	if err != nil {
		return object.File{}, err
	}
	defer release()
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
