// Package itinerary manages versioned items and their position in a day's timeline.
package itinerary

import (
	"errors"
	"io/fs"
	"maps"
	"net/url"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Register binds item commands, conflict projections and history checks.
func Register(e *changes.Engine) {
	e.Register("createItem", changes.Policy{}, create)
	e.Register("patchItem", changes.Policy{}, edit)
	e.Register("moveItem", changes.Policy{}, edit)
	e.Register("reorderDay", changes.Policy{NoAppend: true}, reorderDay)
	e.Register("deleteItem", changes.Policy{}, edit)
	for _, name := range []string{"addCandidate", "patchCandidate", "removeCandidate", "orderCandidates", "chooseCandidate", "cancelChoice"} {
		e.Register(name, changes.Policy{}, editCandidate)
	}
	e.Project("item", project)
	e.Guard("item", guard)
	e.PositionNewItem(approvedPosition)
	e.TrackLink("booking", "item_id", "item", "booking_id")
}

// Get returns the same representation used for day views and conflicts.
func Get(v *changes.View, id string) (core.Data, error) {
	r, ok := v.Get("item", id)
	if !ok {
		return nil, &core.Error{Code: core.NotFound}
	}
	return render(v, r)
}

func render(v *changes.View, r core.Record) (core.Data, error) {
	if !fields.String(r.Data["sort"], maxKeyLength) {
		return nil, diagnostic.At("itinerary", "read item position", fs.ErrInvalid)
	}
	d := v.Render(r)
	if d == nil {
		return nil, diagnostic.At("itinerary", "read item", fs.ErrInvalid)
	}
	return d, nil
}

func project(v *changes.View, r core.Record) core.Data {
	if !fields.String(r.Data["sort"], maxKeyLength) || validate(v, r.Data, false) != nil {
		return nil
	}
	public := core.Data{"date": r.Data["date"], "sort": r.Data["sort"]}
	for _, key := range properties {
		public[key] = r.Data[key]
	}
	if r.Data["candidates"] != nil {
		for _, key := range []string{"candidates", "chosen_candidate_id", "decide_by"} {
			public[key] = r.Data[key]
		}
	}
	completeDetails(public)
	r.Data = public
	d := r.Public()
	booking, linked := schedule.Linked(v, r.ID)
	d["needs_booking"], d["booking_id"] = linked, nil
	if linked {
		d["booking_id"] = booking.ID
	}
	attachments.Include(v, "item", r.ID, d)
	if d["chosen_candidate_id"] != nil {
		d["cover_photo_id"] = public["cover_photo_id"]
	}
	projectOptions(v, d)
	mapLink(d)
	return d
}

func mapLink(d core.Data) {
	// Keep an automatic search out of storage so renaming the place always
	// updates the query. A manual URL survives a rename until explicitly cleared.
	if place := core.Object(d["place"]); place != nil && place["maps_url"] == nil {
		place["maps_url"] = "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(place.String("name"))
	}
}

func create(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if c.Target != "" {
		return changes.Result{}, core.Invalid("item_id")
	}
	if c.Version != nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	input := maps.Clone(c.Input)
	delete(input, "after")
	data, err := document(ed.View, nil, input, c.NewCandidateIDs...)
	if err != nil {
		return changes.Result{}, err
	}
	id := c.ReservedID
	if id == "" {
		id = core.NewID()
	}
	next := core.Record{Key: core.Key{Kind: "item", ID: id}, BookID: ed.BookID, Data: data}
	if err = checkPhotos(ed.View, next.ID, data); err != nil {
		return changes.Result{}, err
	}
	if err = positionNew(ed, &next, c.Input); err != nil {
		return changes.Result{}, err
	}
	item, err := ed.Create("item", next.ID, next.Data, "")
	if err != nil {
		return changes.Result{}, diagnostic.At("itinerary", "create item", err)
	}
	return saved(ed, item, c.Input, 201)
}

func edit(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	item, err := ed.Check("item", c.Target, c.Version)
	if err != nil {
		if problem, ok := errors.AsType[*core.Error](err); ok && problem.Code == core.VersionConflict && core.Object(problem.Current) == nil {
			return changes.Result{}, diagnostic.At("itinerary", "read item", fs.ErrInvalid)
		}
		return changes.Result{}, diagnostic.At("itinerary", "check version", err)
	}
	switch c.Name {
	case "deleteItem":
		return remove(ed, item, c)
	case "moveItem":
		return move(ed, item, c.Input)
	}
	data, err := document(ed.View, item.Data, c.Input, c.NewCandidateIDs...)
	if err != nil {
		return changes.Result{}, err
	}
	if core.Undecided(data) {
		if _, linked := schedule.Linked(ed.View, item.ID); linked {
			return changes.Result{}, core.Rule("item_undecided")
		}
	}
	if err = checkPhotos(ed.View, item.ID, data); err != nil {
		return changes.Result{}, err
	}
	next, err := ed.Update(item, c.Version, data)
	if err != nil {
		return changes.Result{}, diagnostic.At("itinerary", "update item", err)
	}
	return saved(ed, next, c.Input, 200)
}

func checkPhotos(v *changes.View, id string, d core.Data) error {
	cover, chosen := d.String("cover_photo_id"), d.String("chosen_candidate_id")
	for _, raw := range candidateList(d) {
		option := core.Object(raw).String("id")
		selected := ""
		if chosen == option {
			selected, cover = cover, ""
		}
		if err := attachments.CheckPrimary(v, "candidate", option, selected, d.String("type")); err != nil {
			return err
		}
	}
	return attachments.CheckPrimary(v, "item", id, cover, d.String("type"))
}

func saved(ed *changes.Editor, item core.Record, input core.Data, status int) (changes.Result, error) {
	if need, ok := input["needs_booking"].(bool); ok {
		if err := schedule.SyncBooking(ed, item, need); err != nil {
			return changes.Result{}, diagnostic.At("itinerary", "sync booking", err)
		}
	}
	body, err := render(ed.View, item)
	return changes.Result{Status: status, Body: body}, err
}

func remove(ed *changes.Editor, item core.Record, c changes.Command) (changes.Result, error) {
	if len(c.Input) != 0 {
		return changes.Result{}, core.Invalid("body")
	}
	item.DeletedAt = &ed.Now
	if err := clearDisplaced(ed, item); err != nil {
		return changes.Result{}, err
	}
	if err := schedule.SyncBooking(ed, item, false); err != nil {
		return changes.Result{}, diagnostic.At("itinerary", "detach booking", err)
	}
	if err := ed.Delete(item, c.Version); err != nil {
		return changes.Result{}, diagnostic.At("itinerary", "delete item", err)
	}
	if ed.Actor.Via == core.MCP {
		// Clearing an explicit selection before removal also advances the
		// parent version. Report the actual tombstone inside this transaction.
		return changes.Result{Status: 204, Body: core.Data{"id": item.ID, "version": ed.Revision(item.Key), "deleted": true}}, nil
	}
	return changes.Result{Status: 204}, nil
}

// Undo restores the previous timeline before it tries to restore these legs.
func clearDisplaced(ed *changes.Editor, next core.Record) error {
	for _, leg := range schedule.Displaced(ed.View, next) {
		if err := ed.Delete(leg, &leg.Version); err != nil {
			return diagnostic.At("itinerary", "remove displaced leg", err)
		}
	}
	return nil
}
