package changes

import (
	"context"
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// UploadPreflight returns a check for successive downloads in one request.
// The first call evaluates the actual batch with a destination reservation
// in place of each upload. Later calls recheck access and repeat the batch
// only if the book changed. The caller must still commit via ApplyChanges.
func (e *Engine) UploadPreflight(req Request, commands []Command, summary string, preview Handler) func(context.Context) error {
	dry := *e
	dry.commands = maps.Clone(e.commands)
	for _, name := range []string{"addPhoto", "uploadAttachment"} {
		if b, ok := dry.commands[name]; ok {
			b.handle = preview
			dry.commands[name] = b
		}
	}
	db := &preflightRepository{Repository: e.db}
	dry.db = db
	// A memorized success must never authorize a new network request.
	req.IdempotencyKey = ""
	return func(ctx context.Context) error {
		if preview == nil {
			return core.Invalid("ops")
		}
		if db.versions != nil {
			if same, err := db.unchanged(ctx, e, req.Actor); same || err != nil {
				return err
			}
		}
		_, err := dry.ApplyChanges(ctx, req, commands, summary)
		return err
	}
}

type preflightRepository struct {
	state.Repository
	scope    state.Scope
	versions map[core.Key]int64
}

func (r *preflightRepository) Run(ctx context.Context, scope state.Scope, evaluate func(*state.Image) (*state.Delta, error)) error {
	var rejected error
	err := r.Repository.Run(ctx, scope, func(img *state.Image) (*state.Delta, error) {
		// Use the same isolated book and history maps as an MCP proposal.
		// No reference to the simulation escapes, even in a memory store.
		sandbox := Editor{View: &View{Actor: core.Actor{Via: core.MCP}, image: img}}
		sandbox.captureBefore()
		if _, rejected = evaluate(sandbox.previous); rejected != nil {
			// A conflict may include current book data. Validate the grant
			// before returning even a failed preview to the client.
			return &state.Delta{}, nil
		}
		r.scope = scope
		r.scope.History = false
		r.versions = make(map[core.Key]int64, len(img.Records))
		for key, row := range img.Records {
			r.versions[key] = row.Version
		}
		// An empty delta still runs storage's current grant check under
		// the book lock. There are no writes, file adoptions or replays.
		return &state.Delta{}, nil
	})
	if err != nil {
		return err
	}
	return rejected
}

// Compare the complete set, including members, parents, targets, attachments
// and tombstones. Neither entity contents nor an editor outlive a transaction.
func (r *preflightRepository) unchanged(ctx context.Context, e *Engine, actor core.Actor) (bool, error) {
	same := false
	err := r.Repository.Run(ctx, r.scope, func(img *state.Image) (*state.Delta, error) {
		if _, err := e.view(actor, r.scope, Policy{}, img); err != nil {
			return nil, err
		}
		if len(img.Records) != len(r.versions) {
			return nil, nil
		}
		for key, row := range img.Records {
			if version, ok := r.versions[key]; !ok || version != row.Version {
				return nil, nil
			}
		}
		same = true
		return &state.Delta{}, nil
	})
	return same, err
}
