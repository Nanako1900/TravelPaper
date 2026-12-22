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
	if b.policy.Join {
		if req.BookID != "" || cmd.Target == "" {
			return Result{}, &core.Error{Code: core.NotFound}
		}
		if req.Actor.Via != core.Web {
			return Result{}, &core.Error{Code: core.HumanOnly}
		}
		req.BookID, err = e.db.InviteBook(ctx, cmd.Target)
		if err != nil {
			return Result{}, diagnostic.At("changes", "resolve invitation", err)
		}
	}
	if err = checkRequest(req.Actor, req.BookID); err != nil {
		return Result{}, err
	}
	if req.GroupID != "" && (req.Actor.Via == core.MCP || b.policy.NoAppend || b.policy.CreateBook || b.policy.Join || !core.ValidID(req.GroupID)) {
		return Result{}, core.Invalid("X-Change-Set")
	}
	scope := state.Scope{BookID: req.BookID, UserID: req.Actor.UserID, Clock: e.timeNow,
		Recovery:  req.Actor.Via == core.Web && (b.policy.AllowDeleted || cmd.Name == "leaveBook" && fp != nil),
		History:   req.GroupID != "" || b.policy.History || req.Actor.Via == core.MCP || b.policy.Snapshots,
		Snapshots: b.policy.Snapshots, Write: true, Replay: fp}
	if cmd.Name == "useAlbumPhoto" {
		scope.AlbumID = cmd.Target
	}
	if b.policy.CreateBook || b.policy.Join {
		scope.UserID = ""
	}
	if req.Actor.Via == core.Web && req.GroupID == "" && len(cmd.Input) == 0 && core.ValidID(cmd.Target) {
		switch cmd.Name {
		case "cancelTransfer":
			if cmd.Version != nil {
				scope.Withdrawal = &state.Withdrawal{TransferID: cmd.Target, Version: *cmd.Version}
			}
		case "revertChangeSet":
			scope.Withdrawal = &state.Withdrawal{GroupID: cmd.Target}
		}
	}
	if req.Actor.Via == core.MCP && req.Actor.Connection != nil {
		scope.Grant = &state.Grant{ID: req.Actor.AIConnectionID, UserID: req.Actor.UserID,
			Creating: b.policy.CreateBook, Hold: req.Actor.Connection.HoldChanges}
	}
	if (cmd.Name == "confirmChangeSet" || cmd.Name == "discardChangeSet") && core.ValidID(cmd.Target) {
		scope.OpeningID = cmd.Target
	}
	var result Result
	var replayBook, replayMember string
	err = e.db.Run(ctx, scope, func(img *state.Image) (*state.Delta, error) {
		if b.policy.Join && !enabled(img, scope.BookID, cmd.Target) {
			return nil, &core.Error{Code: core.NotFound}
		}
		policy := b.policy
		if fp != nil && img.Replay != nil && fp.Request == img.Replay.Request {
			// A retry of an archive is a read, even when the archive succeeded.
			policy.Unarchive = true
			if cmd.Name == "requestBookDeletion" || cmd.Name == "approveBookDeletion" || cmd.Name == "leaveBook" {
				policy.AllowDeleted = true
			}
		}
		view, gateErr := e.view(req.Actor, scope, policy, img)
		if gateErr != nil {
			return nil, gateErr
		}
		if policy.RequireIdempotency && fp == nil {
			return nil, core.Invalid("Idempotency-Key")
		}
		if fp != nil && img.Replay != nil && fp.Request != img.Replay.Request {
			return nil, core.Rule("idempotency_key_reused")
		}
		if policy.Join {
			if joinErr := view.joinIdentity(cmd.Input, img.Replay != nil); joinErr != nil {
				return nil, joinErr
			}
		}
		if fp != nil && img.Replay != nil {
			if !policy.CreateBook && img.Replay.MemberID != view.Actor.MemberID {
				return nil, &core.Error{Code: core.NotFound}
			}
			result = Result{Status: img.Replay.Status, GroupID: img.Replay.GroupID}
			if len(img.Replay.Body) > 0 {
				if decodeErr := core.Decode(img.Replay.Body, &result.Body); decodeErr != nil {
					return nil, diagnostic.At("changes", "decode replay", decodeErr)
				}
			}
			if policy.CreateBook {
				if result.Status == 202 {
					return nil, nil
				}
				replayMember = img.Replay.MemberID
				replayBook = core.Object(result.Body).String("book_id")
				if !core.ValidID(replayBook) {
					return nil, &core.Error{Code: core.NotFound}
				}
			}
			return nil, nil
		}
		ed, startErr := view.start(req.GroupID)
		if startErr != nil {
			return nil, startErr
		}
		ed.captureBefore()
		// Snapshots and day reorders must be called individually. Both
		// remain part of the connection's ongoing edit and its review limits.
		if req.Actor.Via == core.MCP && (!policy.NoAppend || cmd.Name == "createSnapshot" || cmd.Name == "reorderDay") && !policy.CreateBook {
			ed.continueAIGroup()
		}
		reply, handleErr := b.handle(ed, cmd)
		if handleErr != nil {
			return nil, diagnostic.At("changes", "apply command", handleErr)
		}
		if linkErr := ed.refreshLinks(); linkErr != nil {
			return nil, diagnostic.At("changes", "update linked versions", linkErr)
		}
		if cmd.Name == "reorderDay" {
			ed.noteReorder(cmd.Target)
		}
		if (policy.Join || policy.CreateBook) && !view.bound() {
			return nil, diagnostic.At("changes", "check new membership", errors.New("missing account binding"))
		}
		if prepareErr := ed.prepareGroup(cmd, &reply); prepareErr != nil {
			return nil, diagnostic.At("changes", "prepare change set", prepareErr)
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
	if replayBook != "" {
		// A new-book retry runs under a fresh random ID. Check the original
		// book in a separate read after releasing the key and its locks.
		if err := e.Read(ctx, req.Actor, replayBook, func(v *View) error {
			if replayMember != v.Actor.MemberID {
				return &core.Error{Code: core.NotFound}
			}
			return nil
		}); err != nil {
			return Result{}, err
		}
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
		if v.journal().StatusOf(g) == "" {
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
		ed.delta.Memo = &state.Memo{Request: fp.Request, Status: reply.Status, Body: body, GroupID: reply.GroupID, MemberID: ed.Actor.MemberID}
	}
	return nil
}
