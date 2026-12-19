package history

import (
	"errors"
	"reflect"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

type restoration struct {
	ed       *changes.Editor
	source   string
	restored int
	skipped  []core.Data
	settled  bool
}

func newRestoration(ed *changes.Editor, source string, ledger bool) (*restoration, error) {
	r := &restoration{ed: ed, source: source, skipped: []core.Data{}}
	if ledger {
		var err error
		r.settled, err = ed.Settled()
		if err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *restoration) skip(key core.Key, reason string) {
	item := address(key)
	item["reason"] = reason
	r.skipped = append(r.skipped, item)
}

func (r *restoration) result() changes.Result {
	body := core.Data{"change_set_id": nil, "restored": r.restored, "skipped": r.skipped}
	if r.restored > 0 {
		body["change_set_id"] = r.ed.GroupID()
	}
	return changes.Result{Body: body}
}

func restoreDifference(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if c.Target != "" {
		return changes.Result{}, core.Invalid("body")
	}
	if _, group := c.Input["change_set_id"]; group {
		if len(c.Input) != 1 || !core.ValidID(c.Input.String("change_set_id")) {
			return changes.Result{}, core.Invalid("change_set_id")
		}
		if c.Version != nil {
			return changes.Result{}, core.Invalid("If-Match")
		}
		return restoreGroup(ed, c.Input.String("change_set_id"))
	}
	key, err := parseKey(c.Input)
	if err != nil {
		return changes.Result{}, err
	}
	if c.Version == nil || *c.Version < 0 || *c.Version > 999999999999999 {
		return changes.Result{}, core.Invalid("If-Match")
	}
	from, err := ed.Snapshot(c.Input.String("from"))
	if err != nil {
		return changes.Result{}, err
	}
	if !ed.CanReadHistory(key) || !from.View.CanReadHistory(key) {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	before, had := from.View.Get(key.Kind, key.ID)
	current, has := ed.Get(key.Kind, key.ID)
	if !had && !has && ed.Revision(key) == 0 && from.View.Revision(key) == 0 {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	d := difference{key, project(before), project(current)}
	if *c.Version != current.Version {
		return changes.Result{}, conflict(d)
	}
	return restoreOne(ed, d, from, c.Input.String("field"))
}

func parseKey(body core.Data) (core.Key, error) {
	if !core.ValidID(body.String("from")) {
		return core.Key{}, core.Invalid("from")
	}
	kind := body.String("entity")
	if columns[kind] == nil {
		return core.Key{}, core.Invalid("entity")
	}
	if _, supplied := body["field"]; supplied && !slices.Contains(columns[kind], body.String("field")) {
		return core.Key{}, core.Invalid("field")
	}
	if kind == "day" {
		if !fields.Only(body, "from", "entity", "date", "field") || !fields.Date(body.String("date")) {
			return core.Key{}, core.Invalid("date")
		}
		return core.Key{Kind: kind, ID: body.String("date")}, nil
	}
	if !fields.Only(body, "from", "entity", "entity_id", "field") || !core.ValidID(body.String("entity_id")) {
		return core.Key{}, core.Invalid("entity_id")
	}
	return core.Key{Kind: kind, ID: body.String("entity_id")}, nil
}

func conflict(d difference) error {
	current := address(d.key)
	current["version"], current["updated_by_member_id"] = d.after.Version, nullable(d.after.By)
	d.before = core.Record{}
	current["fields"] = d.fields()
	return &core.Error{Code: core.VersionConflict, Current: current}
}

func restoreOne(ed *changes.Editor, d difference, from changes.Snapshot, field string) (changes.Result, error) {
	if field != "" && (d.after.ID == "" || d.before.ID == "" && d.key.Kind != "day") {
		return changes.Result{}, core.Invalid("field")
	}
	if !d.changed() || field != "" && reflect.DeepEqual(d.before.Data[field], d.after.Data[field]) {
		return (&restoration{skipped: []core.Data{}}).result(), nil
	}
	r, err := newRestoration(ed, from.ID, category[d.key.Kind] == "ledger")
	if err != nil {
		return changes.Result{}, err
	}
	// A single field must not transplant a quote into a different
	// settlement unit. Whole-record guards compare the hidden unit too.
	if d.key.Kind == "rate" && field == "rate" && from.View.Book().Data.String("settle_currency") != ed.Book().Data.String("settle_currency") {
		r.skip(d.key, "conflict")
		return r.result(), nil
	}
	reason, err := r.apply(d, field)
	if err != nil {
		return changes.Result{}, err
	}
	if reason != "" {
		r.skip(d.key, reason)
	}
	return r.result(), nil
}

func (r *restoration) apply(d difference, field string) (string, error) {
	if reason := r.protected(d); reason != "" {
		return reason, nil
	}
	ok, err := r.ed.RestoreRecord(r.source, d.key, field)
	if err != nil {
		return skipReason(err)
	}
	if ok {
		r.restored++
	}
	return "", nil
}

func (r *restoration) protected(d difference) string {
	if r.settled && category[d.key.Kind] == "ledger" && d.content().PrivateTo == "" {
		return "settled"
	}
	switch d.key.Kind {
	case "transfer":
		if d.before.Data.String("status") == "confirmed" || d.after.Data.String("status") == "confirmed" {
			return "settled"
		}
	case "journal":
		if d.content().Data.String("member_id") != r.ed.Actor.MemberID {
			return "forbidden"
		}
	case "attachment":
		// Filing requires the attachment module's storage checks.
		return "forbidden"
	case "item":
		if d.before.ID == "" {
			if _, linked := schedule.Linked(r.ed.View, d.key.ID); linked {
				return "referenced"
			}
		}
	}
	return ""
}

// Only domain-level refusal is a partial restore. A failed transaction or
// exceeding the operation bound must roll the entire request back.
func skipReason(err error) (string, error) {
	problem, ok := errors.AsType[*core.Error](err)
	if !ok {
		return "", err
	}
	switch problem.Code {
	case core.Forbidden, core.HumanOnly:
		return "forbidden", nil
	case core.NotFound:
		return "referenced", nil
	case core.VersionConflict:
		return "conflict", nil
	case core.RuleViolation:
		switch problem.Rule {
		case "change_set_not_appendable":
			return "", err
		case "already_exists", "invalid_leg_endpoints":
			return "referenced", nil
		default:
			return "conflict", nil
		}
	}
	return "", err
}
