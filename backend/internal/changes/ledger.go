package changes

import (
	"reflect"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Reverting distinguishes an inverse operation from approval of a proposal.
func (v *View) Reverting() bool { return v.retracted != nil }

// TransferMark returns whether the caller marked the transfer and whether
// the mark itself confirmed receipt. The immutable first write survives
// rename, reassignment of a member name, cancellation and undo. It is the
// account that made the mark, not the latest editor, that owns it.
// Callers must load history. No proof gives no extra permission.
func (v *View) TransferMark(id string) (byCaller, oneStep bool) {
	g, op := v.transferOrigin(id)
	if g == nil {
		return false, false
	}
	oneStep = op.After.Data.String("status") == "confirmed"
	// No AI creation is proof of an authorized one-step confirmation.
	return g.UserID == v.Actor.UserID && (!oneStep || g.Via == core.Web), oneStep
}

// RecordedReceipt identifies a one-step receipt from the immutable creation.
// A live binding alone cannot distinguish it from someone marking a payment
// to an unclaimed name. Authorization still requires TransferMark and the
// current recipient's membership.
func (v *View) RecordedReceipt(id string) bool {
	g, op := v.transferOrigin(id)
	if g == nil || g.Via != core.Web || g.MemberID == "" || g.MemberID != op.After.By ||
		g.MemberID != op.After.Data.String("to_member_id") || op.After.Data.String("status") != "confirmed" {
		return false
	}
	return reflect.DeepEqual(v.image.Records[op.After.Key].Data, op.After.Data)
}

func (v *View) transferOrigin(id string) (*state.Group, *state.Operation) {
	key := core.Key{Kind: "transfer", ID: id}
	row, ok := v.image.Records[key]
	if !ok || row.BookID != v.BookID || row.PrivateTo != "" {
		return nil, nil
	}
	for _, group := range v.image.Groups {
		if group.BookID != v.BookID || group.UserID == "" {
			continue
		}
		for i := range group.Ops {
			op := &group.Ops[i]
			first := op.After
			if first.Key == key && first.BookID == v.BookID && first.PrivateTo == "" && first.Version == 1 &&
				op.Action == "create" && op.Before == nil && first.DeletedAt == nil {
				return group, op
			}
		}
	}
	return nil, nil
}

// withdrawalMember grants no book access. It can bind a web cancellation
// only to the departed payer who actually created the pending mark. In
// particular, never replay an earlier response or invert a mixed group.
func (v *View) withdrawalMember(w state.Withdrawal) string {
	if v.image.Replay != nil {
		return ""
	}
	if w.GroupID != "" {
		g := v.image.Groups[w.GroupID]
		if g == nil || g.Status != "applied" || len(g.Ops) != 1 || v.image.Reversed[g.Ops[0].ID] != "" {
			return ""
		}
		w.TransferID, w.Version = g.Ops[0].After.ID, g.Ops[0].After.Version
	}
	g, op := v.transferOrigin(w.TransferID)
	if g == nil || g.UserID != v.Actor.UserID || w.GroupID != "" && g.ID != w.GroupID ||
		op.After.Data.String("status") != "sent" || op.After.Data.String("from_member_id") != g.MemberID {
		return ""
	}
	r := v.image.Records[op.After.Key]
	if r.DeletedAt != nil || r.Version != w.Version || r.Data.String("status") != "sent" ||
		r.Data.String("from_member_id") != g.MemberID {
		return ""
	}
	return g.MemberID
}

// RateID returns the permanent key for this book and currency. A rate may
// be undone, but reusing version 1 would let an old If-Match edit a new rate.
func (v *View) RateID(currency string) string {
	for _, r := range v.image.Records {
		if r.Kind == "rate" && r.BookID == v.BookID && r.PrivateTo == "" && r.Data.String("currency") == currency {
			return r.ID
		}
	}
	return ""
}

// CreateRate retains the version lineage across undo and a later PUT.
// Both first publication and restoration use the normal operation journal.
func (ed *Editor) CreateRate(currency string, data core.Data) (core.Record, error) {
	if currency == "" || data.String("currency") != currency {
		return core.Record{}, core.Invalid("currency")
	}
	id := ed.RateID(currency)
	if id == "" {
		return ed.Create("rate", "", data, "")
	}
	current := ed.image.Records[core.Key{Kind: "rate", ID: id}]
	if current.DeletedAt == nil {
		return core.Record{}, core.Rule("already_exists")
	}
	next := current
	next.Data = data
	next.DeletedAt = nil
	return ed.historical(&current, next, "create")
}

// PreviousExpenses returns the before images of visible edits still current.
// The old split matters when someone edits a participant out of an expense.
func (v *View) PreviousExpenses() map[string]core.Data {
	out := map[string]core.Data{}
	j := v.journal()
	add := func(op state.Operation) {
		if op.Action != "update" || op.After.Kind != "expense" || op.Before == nil || op.Before.PrivateTo != "" || op.After.PrivateTo != "" || !j.Visible(op) {
			return
		}
		row, ok := v.image.Records[op.After.Key]
		if ok && row.Version == op.After.Version && row.DeletedAt == nil && row.PrivateTo == "" {
			out[row.ID] = core.Clone(op.Before.Data)
		}
	}
	if v.image.ExpenseEdits != nil {
		for _, op := range v.image.ExpenseEdits {
			add(op)
		}
		return out
	}
	for _, g := range v.image.Groups {
		if g.BookID == v.BookID {
			for _, op := range g.Ops {
				add(op)
			}
		}
	}
	return out
}
