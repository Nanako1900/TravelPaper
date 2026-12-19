package history

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Restrict a comparison restore to visible content operations. Identity,
// access settings and immutable snapshot markers are not history entities.
func restoreGroup(ed *changes.Editor, id string) (changes.Result, error) {
	group, err := ed.Change(id)
	if err != nil {
		return changes.Result{}, err
	}
	switch group.String("status") {
	case "applied", "partially_reverted":
	default:
		return changes.Result{}, core.Rule("not_applied")
	}
	ops, _ := group["ops"].([]core.Data)
	ledger := ed.LedgerChanges(id)
	r, err := newRestoration(ed, "", len(ledger) > 0)
	if err != nil {
		return changes.Result{}, err
	}
	keys := map[string]core.Key{}
	var ids []string
	for _, op := range ops {
		key, ok := operationKey(ed.View, op)
		if op.Bool("reverted") || !ok {
			continue
		}
		if reason := r.restricted(key, op, ledger[op.String("id")]); reason != "" {
			r.skip(key, reason)
			continue
		}
		ids = append(ids, op.String("id"))
		keys[op.String("id")] = key
	}
	return r.reverse(id, ids, keys)
}

// Removing a selected book photo also journals a cover-only edit. Never
// accept a settings, invitation or lifecycle operation alongside it.
func operationKey(v *changes.View, op core.Data) (core.Key, bool) {
	key := core.Key{Kind: op.String("entity"), ID: op.String("entity_id")}
	switch key.Kind {
	case "day":
		key.ID = op.String("date")
	case "attachment":
		return key, readable(v, key)
	case "book":
		fields, _ := op["fields"].([]core.Data)
		if !v.CanRestoreFiles() || key.ID != v.BookID || op.String("action") != "update" ||
			len(fields) != 1 || fields[0].String("name") != "cover_photo_id" {
			return core.Key{}, false
		}
		id := fields[0].String("before")
		if id == "" {
			id = fields[0].String("after")
		}
		file := core.Key{Kind: "attachment", ID: id}
		return file, core.ValidID(id) && readable(v, file)
	}
	return key, columns[key.Kind] != nil
}

func (r *restoration) reverse(id string, ids []string, keys map[string]core.Key) (changes.Result, error) {
	if len(ids) == 0 {
		if len(r.skipped) == 0 {
			return changes.Result{}, core.Rule("not_applied")
		}
		return r.result(), nil
	}
	result, err := r.ed.ReverseOps(id, ids)
	if err != nil {
		return changes.Result{}, err
	}
	results, _ := core.Object(result.Body)["results"].([]core.Data)
	for _, item := range results {
		if item.String("outcome") == "reverted" {
			r.operations++
		} else {
			r.skip(keys[item.String("op_id")], "conflict")
		}
	}
	return r.result(), nil
}

// For an operation that deleted its row, use the visible before image for
// ownership. ReverseOps still verifies versions and the module replay guard.
func (r *restoration) restricted(key core.Key, op core.Data, shared bool) string {
	if key.Kind == "attachment" && !r.ed.CanRestoreFiles() {
		return "forbidden"
	}
	if shared && r.settled {
		return "settled"
	}
	if key.Kind != "journal" && key.Kind != "transfer" {
		return ""
	}
	row, exists := r.ed.Get(key.Kind, key.ID)
	data := row.Data
	if !exists {
		data = core.Data{}
		fields, _ := op["fields"].([]core.Data)
		for _, f := range fields {
			data[f.String("name")] = f["before"]
		}
	}
	if key.Kind == "journal" {
		if data.String("member_id") != r.ed.Actor.MemberID || !r.ed.OwnsJournal(key.ID) {
			return "forbidden"
		}
		return ""
	}
	if key.Kind == "transfer" && data.String("status") == "confirmed" {
		return "settled"
	}
	return ""
}
