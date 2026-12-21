// Package legs manages the routes between adjacent itinerary items.
package legs

import (
	"io/fs"
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Register installs the commands, common response projection and replay checks.
func Register(e *changes.Engine) {
	e.Register("upsertLeg", changes.Policy{History: true}, upsert)
	e.Register("patchLeg", changes.Policy{}, edit)
	e.Register("deleteLeg", changes.Policy{}, edit)
	e.Project("leg", project)
	e.Guard("leg", guard)
}

type route struct {
	date, from, to string
}

var (
	modes     = schedule.LegModes()
	patchKeys = []string{"mode", "line", "minutes", "cost", "cost_per_person", "note", "maps_url"}
	legKeys   = append(slices.Clone(patchKeys), "date", "from_item_id", "to_item_id")
)

// Only a validated, explicit null may stand for the overnight stay.
func identify(d core.Data) (route, error) {
	if !fields.Date(d.String("date")) {
		return route{}, core.Invalid("date")
	}
	for _, k := range []string{"from_item_id", "to_item_id"} {
		if value, ok := d[k]; !ok || value != nil && !core.ValidID(d.String(k)) {
			return route{}, core.Invalid(k)
		}
	}
	r := route{d.String("date"), d.String("from_item_id"), d.String("to_item_id")}
	if r.from == "" && r.to == "" {
		return route{}, core.Rule("invalid_leg_endpoints")
	}
	return r, nil
}

func (r route) check(v *changes.View) error {
	if !schedule.InBook(v, r.date) {
		return core.Rule("date_outside_book")
	}
	if !schedule.Adjacent(schedule.Items(v, r.date), r.from, r.to) {
		return core.Rule("invalid_leg_endpoints")
	}
	return nil
}

// The book write lock covers both the lookup and the resulting edit.
func (r route) find(v *changes.View, except string) (core.Record, bool) {
	for _, leg := range v.List("leg") {
		d := leg.Data
		if leg.ID != except && d.String("date") == r.date && d.String("from_item_id") == r.from && d.String("to_item_id") == r.to {
			return leg, true
		}
	}
	return core.Record{}, false
}

// Called only on detached stored records. Normalize before merging a patch
// so an explicitly supplied legacy mode still fails write validation.
func normalizeStored(d core.Data) {
	if d == nil {
		return
	}
	d["mode"] = schedule.LegMode(d.String("mode"))
	if _, present := d["line"]; !present {
		d["line"] = nil
	}
}

func validate(d core.Data) error {
	_, perPerson := d["cost_per_person"].(bool)
	switch {
	case !slices.Contains(modes, d.String("mode")):
		return core.Invalid("mode")
	case d["line"] != nil && !fields.Text(d["line"], 100):
		return core.Invalid("line")
	case d["minutes"] != nil && !fields.Integer(d["minutes"], 0, 1440):
		return core.Invalid("minutes")
	case d["cost"] != nil && !fields.Money(d["cost"]):
		return core.Invalid("cost")
	case !perPerson:
		return core.Invalid("cost_per_person")
	case d["note"] != nil && !fields.String(d["note"], 500):
		return core.Invalid("note")
	case d["maps_url"] != nil && !fields.URL(d.String("maps_url")):
		return core.Invalid("maps_url")
	}
	return nil
}

func upsert(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	in := cmd.Input
	if cmd.Target != "" || len(in) == 0 {
		return changes.Result{}, core.Invalid("body")
	}
	key, err := identify(in)
	if err != nil {
		return changes.Result{}, err
	}
	current, exists := key.find(ed.View, "")
	expected, bound := in["leg_id"]
	if bound {
		if !core.ValidID(in.String("leg_id")) {
			return changes.Result{}, core.Invalid("leg_id")
		}
		in = maps.Clone(in)
		delete(in, "leg_id")
	}
	data := core.Data{"line": nil, "minutes": nil, "cost": nil, "cost_per_person": false, "note": nil, "maps_url": nil}
	if exists {
		current, err = ed.Check("leg", current.ID, cmd.Version)
		if err != nil {
			return changes.Result{}, diagnostic.At("legs", "check version", err)
		}
		if bound && expected != current.ID || !bound && ed.AmbiguousVersion(current, "date", "from_item_id", "to_item_id") {
			return changes.Result{}, ed.Conflict(current)
		}
		data = current.Data
	} else if cmd.Version != nil || bound {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	if !fields.Only(in, legKeys...) {
		return changes.Result{}, core.Invalid("body")
	}
	if err = key.check(ed.View); err != nil {
		return changes.Result{}, err
	}
	// PUT requires mode even on updates, and replaces cost as a whole.
	if _, ok := in["mode"]; !ok {
		return changes.Result{}, core.Invalid("mode")
	}
	maps.Copy(data, in)
	return save(ed, current, cmd.Version, data)
}

func edit(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	current, err := ed.Check("leg", cmd.Target, cmd.Version)
	if err != nil {
		return changes.Result{}, diagnostic.At("legs", "check version", err)
	}
	if cmd.Name == "deleteLeg" {
		return ed.Remove(cmd, current, "legs", "delete leg")
	}
	in := cmd.Input
	if len(in) == 0 || !fields.Only(in, patchKeys...) {
		return changes.Result{}, core.Invalid("body")
	}
	if in["cost"] != nil && len(core.Object(in["cost"])) == 0 {
		return changes.Result{}, core.Invalid("cost")
	}
	key, err := identify(current.Data)
	if err != nil {
		return changes.Result{}, diagnostic.At("legs", "read stored endpoints", fs.ErrInvalid)
	}
	if err = key.check(ed.View); err != nil {
		return changes.Result{}, err
	}
	normalizeStored(current.Data)
	return save(ed, current, cmd.Version, fields.Merge(current.Data, in))
}

func save(ed *changes.Editor, current core.Record, version *int64, data core.Data) (changes.Result, error) {
	if err := validate(data); err != nil {
		return changes.Result{}, err
	}
	if current.ID == "" {
		next, err := ed.Create("leg", "", data, "")
		return ed.Reply(201, next, diagnostic.At("legs", "save leg", err))
	}
	next, err := ed.Update(current, version, data)
	return ed.Reply(200, next, diagnostic.At("legs", "save leg", err))
}

// Undo, restore and held writes must still fit the current timeline. A
// deletion may remove a displaced leg but cannot rewrite its tombstone.
func guard(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	if !v.SharedChange(before, after) {
		return forbidden
	}
	if after.DeletedAt != nil {
		return changes.CheckDeletion(before, after)
	}
	d := after.Data
	normalizeStored(d)
	key, err := identify(d)
	if !changes.StripRestore(d) || err != nil || validate(d) != nil || !fields.Exact(d, legKeys...) {
		return forbidden
	}
	if before != nil {
		old, oldErr := identify(before.Data)
		if oldErr != nil || old != key {
			return forbidden
		}
	}
	if err = key.check(v); err != nil {
		return err
	}
	if _, exists := key.find(v, after.ID); exists {
		return core.Rule("already_exists")
	}
	return nil
}
