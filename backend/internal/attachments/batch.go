package attachments

import (
	"context"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// MaxBatchPhotos bounds decoding work even for very small compressed inputs.
const MaxBatchPhotos = 16

// ApplyWithPhotos accepts inline and remote sources in one atomic batch.
// The complete batch is authorized before a fetch and rechecked on commit.
func (s *Service) ApplyWithPhotos(ctx context.Context, req changes.Request, ops []changes.Command, summary string, photos map[int]Upload) (changes.Result, error) {
	if req.Actor.Via != core.MCP || len(ops) > 500 || len(photos) == 0 || len(photos) > MaxBatchPhotos {
		return changes.Result{}, core.Invalid("ops")
	}
	if err := s.authorize(ctx, req); err != nil {
		return changes.Result{}, err
	}
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return changes.Result{}, &core.Error{Code: core.RateLimited}
	}

	commands, err := s.photoCommands(req, ops, photos)
	if err != nil {
		return changes.Result{}, err
	}
	uploads, err := s.preparePhotos(ctx, req, commands, summary, photos, object.MaxObjectBytes)
	if err != nil {
		return changes.Result{}, err
	}
	return s.commitUploads(ctx, req, uploads, func() (changes.Result, error) {
		return s.engine.ApplyChanges(ctx, req, commands, summary)
	})
}

// Resolve every marker before spending bandwidth on the first image.
func (s *Service) photoCommands(req changes.Request, ops []changes.Command, photos map[int]Upload) ([]changes.Command, error) {
	commands := slices.Clone(ops)
	count := 0
	for i, cmd := range commands {
		in, supplied := photos[i]
		if cmd.Name == "uploadAttachment" || supplied != (cmd.Name == "addPhoto") {
			return nil, changes.AtOperation(i, core.Invalid("ops"))
		}
		if !supplied {
			continue
		}
		if in.Remote == "" && len(in.Data) == 0 {
			return nil, changes.AtOperation(i, core.Invalid("data_base64"))
		}
		upload, err := s.uploadCommand(req, true, in)
		if err != nil {
			return nil, changes.AtOperation(i, err)
		}
		commands[i] = upload
		count++
	}
	if count != len(photos) {
		return nil, core.Invalid("ops")
	}
	return commands, nil
}

// Complete the detached commands with the packed files, sharing one byte
// budget between downloaded and inline photos.
func (s *Service) preparePhotos(ctx context.Context, req changes.Request, commands []changes.Command, summary string, photos map[int]Upload, remaining int) (map[string]preparedUpload, error) {
	uploads := make(map[string]preparedUpload, len(photos))
	var check func(context.Context) error
	for i, cmd := range commands {
		in, supplied := photos[i]
		if !supplied {
			continue
		}
		if in.Remote != "" {
			// A grant or membership can change during a preceding download.
			if check == nil {
				check = s.engine.UploadPreflight(req, commands, summary, previewUpload)
			}
			if err := check(ctx); err != nil {
				return nil, err
			}
		}
		file, err := s.prepare(ctx, cmd, in)
		if err != nil {
			return nil, changes.AtOperation(i, err)
		}
		// A small compressed input can grow substantially on sanitization.
		remaining -= len(file.raw)
		if remaining < 0 {
			return nil, changes.AtOperation(i, core.ErrTooLarge)
		}
		uploads[file.cmd.ObjectKey] = file
		commands[i] = file.cmd
	}
	return uploads, nil
}
