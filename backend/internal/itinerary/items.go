// Package itinerary manages versioned items and their position in a day's timeline.
package itinerary

import (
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
	e.Register("reorderDay", changes.Policy{NoAppend: true}, reorderDay)
	for _, name := range []string{"createItem", "patchItem", "moveItem", "deleteItem"} {
		e.Register(name, changes.Policy{}, writeItem)
	}
	for _, name := range []string{"addCandidate", "patchCandidate", "removeCandidate", "orderCandidates", "chooseCandidate", "cancelChoice"} {
		e.Register(name, changes.Policy{}, editCandidate)
	}
	e.Project("item", project)
	e.Guard("item", guard)
	e.PositionItem(approvedPosition)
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
	keys := itemKeys
	if r.Data["candidates"] != nil {
		keys = choiceKeys
	}
	public := r.Data.Pick(keys...)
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

func writeItem(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	var item core.Record
	var err error
	input := c.Input
	creating := c.Name == "createItem"
	if creating {
		if err = c.CheckCreate("item_id"); err != nil {
			return changes.Result{}, err
		}
		input = maps.Clone(input)
		delete(input, "after")
	} else {
		item, err = ed.CheckEdit(c, "item", "itinerary", "read item")
		if err != nil {
			return changes.Result{}, err
		}
		switch c.Name {
		case "deleteItem":
			return remove(ed, item, c)
		case "moveItem":
			return move(ed, item, input)
		}
	}
	item.Data, err = document(ed.View, item.Data, input, c.NewCandidateIDs...)
	if err != nil {
		return changes.Result{}, err
	}
	if creating {
		item.Key, item.BookID = core.Key{Kind: "item", ID: c.ReservedID}, ed.BookID
		if item.ID == "" {
			item.ID = core.NewID()
		}
	} else if core.Undecided(item.Data) {
		if _, linked := schedule.Linked(ed.View, item.ID); linked {
			return changes.Result{}, core.Rule("item_undecided")
		}
	}
	if err = checkPhotos(ed.View, item.ID, item.Data); err != nil {
		return changes.Result{}, err
	}
	if creating {
		if err = positionNew(ed, &item, c.Input); err != nil {
			return changes.Result{}, err
		}
		next, createErr := ed.Create("item", item.ID, item.Data, "")
		if _, supplied := c.Input["after"]; supplied && createErr == nil {
			ed.NoteInsertAfter(c.Input.String("after"))
		}
		return saved(ed, next, c.Input, 201, diagnostic.At("itinerary", "create item", createErr))
	}
	next, err := ed.Update(item, c.Version, item.Data)
	return saved(ed, next, c.Input, 200, diagnostic.At("itinerary", "update item", err))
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

func saved(ed *changes.Editor, item core.Record, input core.Data, status int, err error) (changes.Result, error) {
	if need, ok := input["needs_booking"].(bool); err == nil && ok {
		err = diagnostic.At("itinerary", "sync booking", schedule.SyncBooking(ed, item, need))
	}
	if err != nil {
		return changes.Result{}, err
	}
	body, err := render(ed.View, item)
	return changes.Result{Status: status, Body: body}, err
}

func remove(ed *changes.Editor, item core.Record, c changes.Command) (changes.Result, error) {
	if len(c.Input) != 0 {
		return changes.Result{}, core.Invalid("body")
	}
	item.DeletedAt = &ed.Now
	if err := deleteLegs(ed, schedule.Displaced(ed.View, item)); err != nil {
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
func deleteLegs(ed *changes.Editor, legs []core.Record) error {
	for _, leg := range legs {
		if err := ed.Delete(leg, &leg.Version); err != nil {
			return diagnostic.At("itinerary", "remove displaced leg", err)
		}
	}
	return nil
}
