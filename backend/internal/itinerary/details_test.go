package itinerary

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func ticket() core.Data {
	return core.Data{"from": "雾川", "to": "星原", "service": "雾川", "pax": 3}
}

func nights() core.Data {
	return core.Data{"check_in_date": first, "check_out_date": third}
}

func TestNestedTicketMergeAndExplicitTypeChange(t *testing.T) {
	f := fixture()
	created := run(t, f, createInput(core.Data{"type": "transport", "transport": ticket()}))
	want := fields.Merge(ticket(), core.Data{
		"number": nil, "depart_time": nil, "arrive_time": nil, "seat_class": nil,
		"fare": nil, "booking_rule": nil, "reservation_no": nil, "seats": nil, "pickup": nil,
	})
	id := idOf(created)
	equalJSON(t, core.Object(created.Body)["transport"], want)
	booking := core.Data{
		"number": "星原", "depart_time": "23:50", "arrive_time": "01:10", "seat_class": "星原",
		"fare": core.Data{"amount": 1, "currency": "JPY"}, "booking_rule": "sample.ticket_2",
		"reservation_no": "团团", "seats": "雾川", "pickup": "星原",
	}
	run(t, f, command("patchItem", id, 1, core.Data{"transport": booking}))
	patch := core.Data{"fare": core.Data{"amount": 2}, "seats": nil}
	run(t, f, command("patchItem", id, 2, core.Data{"transport": patch}))
	want = fields.Merge(fields.Merge(want, booking), patch)
	equalJSON(t, get(t, f, id)["transport"], want)
	mismatch := core.Rule("item_type_details_mismatch")
	reject(t, f, command("patchItem", id, 3, core.Data{"type": "stay", "stay": nights()}), mismatch)
	equalJSON(t, get(t, f, id)["transport"], want)
	switched := run(t, f, command("patchItem", id, 3, core.Data{"type": "stay", "transport": nil, "stay": nights()}))
	if d := core.Object(switched.Body); d["transport"] != nil || d["type"] != "stay" {
		t.Fatal("type change retained transport")
	}
	reject(t, f, command("patchItem", id, 4, core.Data{"type": "other"}), mismatch)
	run(t, f, command("patchItem", id, 4, core.Data{"type": "other", "stay": nil}))
	if get(t, f, id)["stay"] != nil {
		t.Fatal("stay not cleared")
	}
	for _, bad := range []core.Data{{"transport": ticket()}, {"type": "food", "stay": nights()}, {"type": "stay", "transport": ticket()}} {
		reject(t, f, createInput(bad), mismatch)
	}
}

func TestTransportConstraintsIncludingNestedFare(t *testing.T) {
	f := fixture()
	id := idOf(run(t, f, createInput(core.Data{"type": "transport"})))
	for _, missing := range []string{"from", "to", "service", "pax"} {
		incomplete := ticket()
		delete(incomplete, missing)
		reject(t, f, command("patchItem", id, 1, core.Data{"transport": incomplete}), core.Invalid("transport"))
	}
	run(t, f, command("patchItem", id, 1, core.Data{"transport": ticket()}))
	for key, bad := range map[string][]any{
		"from": {" ", strings.Repeat("雾", 121)}, "to": {nil, strings.Repeat("星", 121)},
		"service": {"", strings.Repeat("团", 81)}, "pax": {0, 13, json.Number("1.5"), "1"},
		"number": {"", strings.Repeat("团", 61)}, "depart_time": {"8:00"}, "arrive_time": {"23:60"},
		"seat_class": {1, strings.Repeat("团", 61)}, "seats": {strings.Repeat("团", 201)}, "pickup": {strings.Repeat("团", 501)},
		"booking_rule":   {".", "sample..ticket", "sample.ticket.", "Sample.ticket", "sample-2", strings.Repeat("a", 101)},
		"reservation_no": {" ", strings.Repeat("团", 61)}, "_user_id": {nil},
		"fare": {core.Data{"amount": 1}, core.Data{"amount": -1, "currency": "JPY"}, core.Data{"amount": 1, "currency": "ZZZ"}},
	} {
		for _, value := range bad {
			reject(t, f, command("patchItem", id, 2, core.Data{"transport": core.Data{key: value}}), core.Invalid("transport"))
		}
	}
	run(t, f, command("patchItem", id, 2, core.Data{"transport": core.Data{"fare": core.Data{"amount": 1, "currency": "JPY"}}}))
	reject(t, f, command("patchItem", id, 3, core.Data{"transport": core.Data{}}), core.Invalid("transport"))
	reject(t, f, command("patchItem", id, 3, core.Data{"transport": core.Data{"fare": core.Data{}}}), core.Invalid("transport.fare"))
}

func TestStayMovesWholeNightsOverLeapDayAndBoundsCheckout(t *testing.T) {
	f := fixture()
	created := run(t, f, createInput(core.Data{"type": "stay", "stay": nights()}))
	id := idOf(created)
	want := fields.Merge(nights(), core.Data{
		"check_in_time": nil, "check_out_time": nil, "room": nil, "guests": nil, "confirmation_no": nil,
	})
	equalJSON(t, core.Object(created.Body)["stay"], want)
	patch := core.Data{"guests": 3, "room": "星原", "confirmation_no": "团团", "check_in_time": "16:00", "check_out_time": "10:00"}
	run(t, f, command("patchItem", id, 1, core.Data{"stay": patch}))
	want = fields.Merge(want, patch)
	equalJSON(t, get(t, f, id)["stay"], want)
	reject(t, f, command("moveItem", id, 2, core.Data{"date": fourth}), core.Rule("date_outside_book"))
	moved := run(t, f, command("moveItem", id, 2, core.Data{"date": third}))
	equalJSON(t, core.Object(moved.Body)["stay"], fields.Merge(want, core.Data{"check_in_date": third, "check_out_date": last}))
	run(t, f, changes.Command{Name: "revertChangeSet", Target: moved.GroupID})
	equalJSON(t, get(t, f, id)["stay"], want)
}

func TestStayValidatesCalendarAndOptionalFields(t *testing.T) {
	f := fixture()
	id := idOf(run(t, f, createInput(core.Data{"type": "stay", "stay": nights()})))
	for _, bad := range []core.Data{
		{"check_in_date": nil}, {"check_out_date": "2028-02-30"}, {"check_in_time": "9:00"}, {"check_out_time": "24:01"},
		{"guests": 0}, {"guests": 13}, {"room": strings.Repeat("团", 121)}, {"confirmation_no": " "},
		{"confirmation_no": strings.Repeat("团", 61)}, {"extra": 1}, {},
	} {
		reject(t, f, command("patchItem", id, 1, core.Data{"stay": bad}), core.Invalid("stay"))
	}
	for _, bad := range []core.Data{{"check_in_date": second}, {"check_out_date": first}, {"check_out_date": "2028-02-26"}} {
		reject(t, f, command("patchItem", id, 1, core.Data{"stay": bad}), core.Rule("invalid_date_range"))
	}
	reject(t, f, command("patchItem", id, 1, core.Data{"stay": core.Data{"check_out_date": "2028-03-03"}}), core.Rule("date_outside_book"))
	reject(t, f, createInput(core.Data{"type": "stay", "stay": core.Data{"check_in_date": first}}), core.Invalid("stay"))
}

func TestUnclaimedNameSurvivesClaimAndHistoricalParticipation(t *testing.T) {
	f := fixture()
	member := f.Seed("member", "", core.Data{"status": "active", "name": "小禾", "_user_id": nil})
	created := run(t, f, createInput(core.Data{"participant_ids": []string{member.ID}}))
	id := idOf(created)
	equalJSON(t, core.Object(created.Body)["participant_ids"], []string{member.ID})
	account := core.Actor{UserID: core.NewID(), Via: core.Web}
	member = f.Image.Records[member.Key]
	member.Data["_user_id"] = account.UserID
	err := f.Engine.Read(t.Context(), account, f.BookID, func(v *changes.View) error {
		d, err := Get(v, id)
		if err != nil {
			return err
		}
		if v.Actor.MemberID != member.ID || d["version"] != json.Number("1") {
			t.Fatal("claim changed the item or member identity")
		}
		equalJSON(t, d["participant_ids"], []string{v.Actor.MemberID})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	member.Data["status"] = "left"
	run(t, f, command("patchItem", id, 1, core.Data{"note": "星原"}))
	equalJSON(t, get(t, f, id)["participant_ids"], []string{member.ID})
	reject(t, f, command("patchItem", id, 2, core.Data{"participant_ids": []string{member.ID}}), &core.Error{Code: core.NotFound})
	run(t, f, command("patchItem", id, 2, core.Data{"participant_ids": []string{}}))
	equalJSON(t, get(t, f, id)["participant_ids"], []string{})
}

func TestParticipantAndPhotoReferencesRejectForeignOrPrivateRows(t *testing.T) {
	f := fixture()
	notFound := &core.Error{Code: core.NotFound}
	for _, value := range []any{nil, "团团", []string{""}, []any{false}, []string{f.Actor.MemberID, f.Actor.MemberID}} {
		reject(t, f, createInput(core.Data{"participant_ids": value}), core.Invalid("participant_ids"))
	}
	reject(t, f, createInput(core.Data{"cover_photo_id": "雾川"}), core.Invalid("cover_photo_id"))
	reject(t, f, createInput(core.Data{"cover_photo_id": core.NewID()}), notFound)
	reject(t, f, createInput(core.Data{"participant_ids": []string{core.NewID()}}), notFound)
	for _, kind := range []string{"member", "attachment"} {
		d := core.Data{"visibility": "book", "role": "photo"}
		if kind == "member" {
			d = core.Data{"status": "active", "name": "团团"}
		}
		for _, change := range []string{"foreign", "private", "unavailable"} {
			row := f.Seed(kind, "", d)
			input := core.Data{"cover_photo_id": row.ID}
			if kind == "member" {
				input = core.Data{"participant_ids": []string{row.ID}}
			}
			switch change {
			case "foreign":
				row.BookID = core.NewID()
			case "private":
				row.PrivateTo = f.Actor.UserID
			case "unavailable":
				if kind == "member" {
					row.Data["status"] = "removed"
				} else {
					row.Data["role"] = "receipt"
				}
			}
			f.Image.Records[row.Key] = row
			reject(t, f, createInput(input), notFound)
		}
	}
	id := idOf(run(t, f, createInput(nil)))
	photo := f.Seed("attachment", "", core.Data{"visibility": "book", "role": "photo", "target": core.Data{"type": "item", "id": id}})
	reject(t, f, createInput(core.Data{"cover_photo_id": photo.ID}), notFound)
	r := run(t, f, command("patchItem", id, 1, core.Data{"cover_photo_id": photo.ID}))
	if core.Object(r.Body)["cover_photo_id"] != photo.ID || itemRow(f, id).Data["cover_photo_id"] != photo.ID {
		t.Fatal("missing book photo")
	}
}

func TestParticipantLimitAcceptsTwelveAndRejectsThirteen(t *testing.T) {
	f := fixture()
	ids := []string{f.Actor.MemberID}
	for range 11 {
		ids = append(ids, f.Seed("member", "", core.Data{"status": "active"}).ID)
	}
	created := run(t, f, createInput(core.Data{"participant_ids": ids}))
	equalJSON(t, core.Object(created.Body)["participant_ids"], ids)
	ids = append(ids, core.NewID())
	reject(t, f, createInput(core.Data{"participant_ids": ids}), core.Invalid("participant_ids"))
}
