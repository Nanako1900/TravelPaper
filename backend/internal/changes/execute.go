package changes

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Execute runs exactly one registered command in a book transaction.
func (e *Engine) Execute(ctx context.Context, req Request, cmd Command) (Result, error) {
	b, ok := e.commands[cmd.Name]
	if !ok {
		return Result{}, core.Invalid("operation")
	}
	return e.run(ctx, req, cmd, b)
}

func fingerprint(req Request, cmd Command) (*state.Fingerprint, error) {
	if req.IdempotencyKey == "" {
		return nil, nil
	}
	body, err := json.Marshal([]any{req.BookID, req.GroupID, cmd})
	if err != nil {
		return nil, diagnostic.At("changes", "encode request", err)
	}
	return &state.Fingerprint{
		Actor:   sha256.Sum256([]byte(req.Actor.UserID + "\x00" + string(req.Actor.Via) + "\x00" + req.Actor.AIConnectionID)),
		Key:     sha256.Sum256([]byte(req.IdempotencyKey)),
		Request: sha256.Sum256(body),
	}, nil
}

func (e *Engine) run(ctx context.Context, req Request, cmd Command, b binding) (Result, error) {
	fp, err := fingerprint(req, cmd)
	if err != nil {
		return Result{}, err
	}
	if b.policy.CreateBook {
		if req.BookID != "" {
			return Result{}, core.Invalid("book_id")
		}
		req.BookID = core.NewID()
	}
	if err = checkRequest(req.Actor, req.BookID); err != nil {
		return Result{}, err
	}
	if req.GroupID != "" && (b.policy.NoAppend || b.policy.CreateBook || b.policy.Join || !core.ValidID(req.GroupID)) {
		return Result{}, core.Invalid("X-Change-Set")
	}
	scope := state.Scope{BookID: req.BookID, UserID: req.Actor.UserID, Now: e.timeNow(), History: req.GroupID != "" || b.policy.History, Write: true, Replay: fp}
	if b.policy.CreateBook || b.policy.Join {
		scope.UserID = ""
	}
	var result Result
	err = e.db.Run(ctx, scope, func(img *state.Image) (*state.Delta, error) {
		view, gateErr := e.view(req.Actor, scope, b.policy, img)
		if gateErr != nil {
			return nil, gateErr
		}
		if fp != nil && img.Replay != nil {
			if fp.Request != img.Replay.Request {
				return nil, core.Rule("idempotency_key_reused")
			}
			result = Result{Status: img.Replay.Status, GroupID: img.Replay.GroupID}
			if len(img.Replay.Body) > 0 {
				if decodeErr := core.Decode(img.Replay.Body, &result.Body); decodeErr != nil {
					return nil, diagnostic.At("changes", "decode replay", decodeErr)
				}
			}
			return nil, nil
		}
		ed, startErr := view.start(req.GroupID)
		if startErr != nil {
			return nil, startErr
		}
		reply, handleErr := b.handle(ed, cmd)
		if handleErr != nil {
			return nil, diagnostic.At("changes", "apply command", handleErr)
		}
		if finishErr := ed.finish(&reply, fp); finishErr != nil {
			return nil, finishErr
		}
		result = reply
		return ed.delta, nil
	})
	if err != nil {
		return Result{}, diagnostic.At("changes", "write book", err)
	}
	return result, nil
}

func (v *View) start(id string) (*Editor, error) {
	a := v.Actor
	g := &state.Group{ID: core.NewID(), BookID: v.BookID, MemberID: a.MemberID, UserID: a.UserID, Via: a.Via, ConnectionID: a.AIConnectionID, Status: "applied", CreatedAt: v.Now, UpdatedAt: v.Now}
	if a.Connection != nil {
		g.ClientName = a.Connection.ClientName
	}
	if id != "" {
		g = v.image.Groups[id]
		if g == nil || g.BookID != v.BookID {
			return nil, &core.Error{Code: core.NotFound}
		}
		if g.UserID != a.UserID || g.MemberID != a.MemberID || g.Via != a.Via || g.ConnectionID != a.AIConnectionID {
			return nil, &core.Error{Code: core.Forbidden}
		}
		if g.Status != "applied" || len(g.Ops) >= maxOperations {
			return nil, core.Rule("change_set_not_appendable")
		}
	}
	return &Editor{View: v, group: g, delta: &state.Delta{Reversed: make(map[string]string)}}, nil
}

func (ed *Editor) finish(reply *Result, fp *state.Fingerprint) error {
	if reply.Status == 0 {
		reply.Status = 200
	}
	if reply.Status < 200 || reply.Status >= 300 {
		return diagnostic.At("changes", "validate result", errors.New("invalid success status"))
	}
	if len(ed.delta.Ops) > 0 {
		if ed.group.MemberID == "" {
			return diagnostic.At("changes", "resolve writer", errors.New("missing member"))
		}
		ed.group.UpdatedAt = ed.Now
		ed.image.Groups[ed.group.ID] = ed.group
		ed.delta.Groups = append(ed.delta.Groups, ed.group)
		reply.GroupID = ed.group.ID
	}
	if fp != nil {
		body, err := json.Marshal(reply.Body)
		if err != nil {
			return diagnostic.At("changes", "encode replay", err)
		}
		ed.delta.Memo = &state.Memo{Request: fp.Request, Status: reply.Status, Body: body, GroupID: reply.GroupID}
	}
	return nil
}
