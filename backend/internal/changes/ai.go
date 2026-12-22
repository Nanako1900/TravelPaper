package changes

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

const aiWindow = 10 * time.Minute

// ApplyChanges validates the complete batch under one book lock. Commands
// are produced by the same, fixed tool adapters as individual requests.
func (e *Engine) ApplyChanges(ctx context.Context, req Request, commands []Command, summary string) (Result, error) {
	if req.Actor.Via != core.MCP || len(commands) == 0 || len(commands) > 500 {
		return Result{}, core.Invalid("ops")
	}
	if summary != "" && !fields.Text(summary, 500) {
		return Result{}, core.Invalid("summary")
	}
	for i, cmd := range commands {
		b, ok := e.commands[cmd.Name]
		if b.policy.HumanOnly || b.policy.Join {
			return Result{}, AtOperation(i, &core.Error{Code: core.HumanOnly})
		}
		if !ok || b.policy.CreateBook || b.policy.NoAppend || b.policy.Snapshots {
			return Result{}, AtOperation(i, core.Invalid("ops"))
		}
	}
	spec := Command{Name: "applyChanges", Input: core.Data{"ops": commands, "summary": summary}}
	return e.run(ctx, req, spec, binding{policy: Policy{History: true}, handle: func(ed *Editor, _ Command) (Result, error) {
		responses := make([]any, 0, len(commands))
		for i, cmd := range commands {
			if ed.Book().Data.Bool("archived") {
				return Result{}, AtOperation(i, &core.Error{Code: core.BookArchived})
			}
			start := len(ed.delta.Ops)
			result, err := e.commands[cmd.Name].handle(ed, cmd)
			if err != nil {
				return Result{}, AtOperation(i, err)
			}
			if err = ed.refreshLinks(); err != nil {
				return Result{}, AtOperation(i, err)
			}
			notePatch(ed.delta.Ops[start:], cmd)
			linkCommand(ed.delta.Ops[start:])
			responses = append(responses, result.Body)
		}
		if summary != "" {
			ed.group.Summary = &summary
			ed.group.Closed = true
		}
		return Result{Body: core.Data{"results": responses}}, nil
	}})
}

// Records are immutable after insertion in the image. Preserve the maps
// before evaluating a command, so eligibility uses the committed state.
// Only the delta chosen by prepareGroup is ever sent to the repository.
func (ed *Editor) captureBefore() {
	copyImage := *ed.image
	copyImage.Records = maps.Clone(ed.image.Records)
	copyImage.Snapshots = maps.Clone(ed.image.Snapshots)
	if ed.Actor.Via == core.MCP {
		copyImage.Trash = maps.Clone(ed.image.Trash)
		copyImage.Reversed = maps.Clone(ed.image.Reversed)
		copyImage.Groups = make(map[string]*state.Group, len(ed.image.Groups))
		for id, g := range ed.image.Groups {
			copyGroup := *g
			copyImage.Groups[id] = &copyGroup
		}
	}
	ed.previous = &copyImage
}

func (ed *Editor) latestAIGroup() (latest *state.Group, waiting bool) {
	a := ed.Actor
	for _, g := range ed.previous.Groups {
		if g.BookID != ed.BookID || g.Via != core.MCP || g.ConnectionID != a.AIConnectionID || g.MemberID != a.MemberID || g.UserID != a.UserID {
			continue
		}
		waiting = waiting || g.Status == "held"
		if latest == nil || g.CreatedAt.After(latest.CreatedAt) || g.CreatedAt.Equal(latest.CreatedAt) && g.ID > latest.ID {
			latest = g
		}
	}
	return latest, waiting
}

func (ed *Editor) appendable(g *state.Group) bool {
	return g != nil && !g.Closed && g.Summary == nil && ed.Now.Sub(g.UpdatedAt) <= aiWindow
}

func (ed *Editor) continueAIGroup() {
	if g, waiting := ed.latestAIGroup(); !waiting && !ed.Actor.Connection.HoldChanges && ed.appendable(g) && g.Status == "applied" {
		copyGroup := *g
		copyGroup.Ops = slices.Clone(g.Ops)
		ed.group = &copyGroup
	}
}

func describe(ed *Editor, c Command) (Result, error) {
	if ed.Actor.Via != core.MCP || len(c.Input) != 1 || !fields.Text(c.Input["summary"], 500) {
		return Result{}, core.Invalid("summary")
	}
	latest, _ := ed.latestAIGroup()
	if !ed.appendable(latest) || latest.Status != "applied" && latest.Status != "held" {
		return Result{}, core.Rule("change_set_not_appendable")
	}
	g := ed.image.Groups[latest.ID]
	summary := c.Input.String("summary")
	g.Summary = &summary
	g.Closed = true
	ed.delta.Groups = append(ed.delta.Groups, g)
	if g.Status == "held" {
		return heldReply(g.ID), nil
	}
	body, err := ed.Change(g.ID)
	return Result{Body: body, GroupID: g.ID}, err
}

func (ed *Editor) prepareGroup(cmd Command, reply *Result) error {
	name := cmd.Name
	if len(ed.delta.Ops) == 0 {
		return nil
	}
	if ed.Actor.Via == core.MCP {
		latest, waiting := ed.latestAIGroup()
		hold := waiting || ed.Actor.Connection.HoldChanges || len(ed.group.Ops) > 30 || deletions(ed.group.Ops) >= 5
		if !hold && slices.ContainsFunc(ed.delta.Ops, affectsLedger) {
			previous := *ed.View
			previous.image = ed.previous
			var err error
			hold, err = previous.Settled()
			if err != nil {
				return err
			}
		}
		if hold {
			switch name {
			case "applyChanges", "createBook", "restoreDifference", "undoChange", "revertChangeSet":
				// A batch already delimits its individual commands. Openings
				// have a separate decision path. Inverses permit partial undo.
			default:
				notePatch(ed.delta.Ops, cmd)
				linkCommand(ed.delta.Ops)
			}
			return ed.hold(latest, reply, name == "restoreDifference")
		}
		if name == "createBook" {
			ed.delta.GrantConnection = ed.Actor.AIConnectionID
			ed.delta.GrantUser = ed.Actor.UserID
		}
		if ed.previous.Groups[ed.group.ID] == nil {
			ed.autoSnapshot("auto_ai")
			return nil
		}
	}
	if name == "restoreSnapshot" {
		ed.autoSnapshot("auto_restore")
		return nil
	}
	if name != "createBook" && name != "createSnapshot" && name != "setFinalSnapshot" {
		ed.dailySnapshot()
	}
	return nil
}

// A single edit may detach a booking or remove a displaced leg before
// touching its primary row. These effects must survive approval together.
func linkCommand(ops []state.Operation) {
	if len(ops) > 1 {
		for i := range ops {
			ops[i].CommandID = ops[0].ID
		}
	}
}

func deletions(ops []state.Operation) int {
	n := 0
	for _, op := range ops {
		if op.Action == "delete" {
			n++
		}
	}
	return n
}

func affectsLedger(op state.Operation) bool {
	sharedReceipt := func(r core.Record) bool {
		return r.Kind == "attachment" && r.PrivateTo == "" && r.Data.String("role") == "receipt"
	}
	if sharedReceipt(op.After) || op.Before != nil && sharedReceipt(*op.Before) {
		return true
	}
	r := op.After
	return r.PrivateTo == "" && (r.Kind == "expense" || r.Kind == "transfer" || r.Kind == "rate")
}

// LedgerChanges identifies active operations that touch shared ledger data.
// Evaluate both sides from the journal without exposing old private fields.
func (v *View) LedgerChanges(groupID string) map[string]bool {
	group := v.image.Groups[groupID]
	j := v.journal()
	out := make(map[string]bool)
	if group == nil || group.BookID != v.BookID || group.Status != "applied" && group.Status != "partially_reverted" {
		return out
	}
	for _, op := range group.Ops {
		if v.image.Reversed[op.ID] == "" && j.Visible(op) && affectsLedger(op) {
			out[op.ID] = true
		}
	}
	return out
}

// Settled reuses the ledger calculation on this exact version of the book.
func (v *View) Settled() (bool, error) {
	if v.engine.settled == nil {
		return false, nil
	}
	return v.engine.settled(v)
}

func (ed *Editor) hold(latest *state.Group, reply *Result, restoring bool) error {
	g := *ed.group
	g.Status = "held"
	g.Ops = nil
	if ed.appendable(latest) && latest.Status == "held" {
		g.ID = latest.ID
		g.CreatedAt = latest.CreatedAt
		g.PreSnapshotID = latest.PreSnapshotID
		g.Pending = slices.Clone(latest.Pending)
	} else if ed.previous.Groups[g.ID] != nil {
		// This operation would cross the threshold of an already applied
		// group. Nothing about that earlier group, even its summary, changes.
		g.ID = core.NewID()
		g.CreatedAt = ed.Now
	}
	if len(g.Pending)+len(ed.delta.Ops) > maxOperations {
		return core.Rule("change_set_not_appendable")
	}
	reverse := make(map[string]string)
	for old, inverse := range ed.delta.Reversed {
		reverse[inverse] = old
	}
	for _, op := range ed.delta.Ops {
		op.Reverses = reverse[op.ID]
		op.Restoring = restoring
		op.GroupID = g.ID
		op.Seq = len(g.Pending) + 1
		if after, ok := ed.insertAfter[op.ID]; ok {
			op.InsertAfter = &after
		}
		g.Pending = append(g.Pending, op)
	}
	g.UpdatedAt = ed.Now
	*ed.image = *ed.previous
	ed.group = &g
	ed.delta = &state.Delta{Groups: []*state.Group{&g}, UploadBytes: ed.delta.UploadBytes}
	if ed.image.Groups[g.ID] == nil && ed.Book().ID != "" {
		ed.autoSnapshot("auto_ai")
	}
	ed.image.Groups[g.ID] = &g
	*reply = heldReply(g.ID)
	return nil
}

func heldReply(id string) Result {
	return Result{Status: 202, GroupID: id, Body: core.Data{"status": "held", "change_set_id": id}}
}
