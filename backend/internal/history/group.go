package history

import (
	"slices"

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
	hasLedger := slices.ContainsFunc(ops, func(op core.Data) bool {
		return !op.Bool("reverted") && category[op.String("entity")] == "ledger"
	})
	r, err := newRestoration(ed, "", hasLedger)
	if err != nil {
		return changes.Result{}, err
	}
	keys := map[string]core.Key{}
	var ids []string
	for _, op := range ops {
		kind := op.String("entity")
		if op.Bool("reverted") || columns[kind] == nil {
			continue
		}
		key := core.Key{Kind: kind, ID: op.String("entity_id")}
		if kind == "day" {
			key.ID = op.String("date")
		}
		if reason := r.restricted(key, op); reason != "" {
			r.skip(key, reason)
			continue
		}
		ids = append(ids, op.String("id"))
		keys[op.String("id")] = key
	}
	return r.reverse(id, ids, keys)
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
			r.restored++
		} else {
			r.skip(keys[item.String("op_id")], "conflict")
		}
	}
	return r.result(), nil
}

// For an operation that deleted its row, use the visible before image for
// ownership. ReverseOps still verifies versions and the module replay guard.
func (r *restoration) restricted(key core.Key, op core.Data) string {
	if key.Kind == "attachment" {
		return "forbidden"
	}
	if key.Kind != "journal" && category[key.Kind] != "ledger" {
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
		if data.String("member_id") != r.ed.Actor.MemberID {
			return "forbidden"
		}
		return ""
	}
	if key.Kind == "transfer" && data.String("status") == "confirmed" {
		return "settled"
	}
	if r.settled && core.Object(data["split"]).String("mode") != "personal" {
		return "settled"
	}
	return ""
}
