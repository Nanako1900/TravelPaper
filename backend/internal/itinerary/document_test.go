package itinerary

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestTimeKindChangesKeepSharedFieldsAndDropOnlyOldProperties(t *testing.T) {
	f := fixture()
	start := core.Data{"kind": "exact", "start": "00:00"}
	created := run(t, f, createInput(core.Data{"time": start}))
	equalJSON(t, core.Object(created.Body)["time"], start)
	id := idOf(created)
	for i, tc := range []struct{ patch, want core.Data }{
		{core.Data{"kind": "range", "end": "23:59"}, core.Data{"kind": "range", "start": "00:00", "end": "23:59"}},
		{core.Data{"start": "10:00"}, core.Data{"kind": "range", "start": "10:00", "end": "23:59"}},
		{core.Data{"kind": "exact"}, core.Data{"kind": "exact", "start": "10:00"}},
		{core.Data{"kind": "period", "label": "雾川"}, core.Data{"kind": "period", "label": "雾川"}},
		{core.Data{"label": "星原"}, core.Data{"kind": "period", "label": "星原"}},
		{core.Data{"kind": "none"}, core.Data{"kind": "none"}},
	} {
		updated := run(t, f, command("patchItem", id, int64(i+1), core.Data{"time": tc.patch}))
		equalJSON(t, core.Object(updated.Body)["time"], tc.want)
	}
}

func TestTimeRequiresCompleteUnambiguousLocalClockOrPeriod(t *testing.T) {
	f := fixture()
	for _, invalid := range []any{
		nil, "none", core.Data{}, core.Data{"kind": "other"}, core.Data{"start": "10:00"},
		core.Data{"kind": "none", "start": "10:00"}, core.Data{"kind": "exact"},
		core.Data{"kind": "exact", "start": "9:00"}, core.Data{"kind": "exact", "start": "24:00"},
		core.Data{"kind": "exact", "start": "09:00", "end": "10:00"},
		core.Data{"kind": "range", "start": "09:00"}, core.Data{"kind": "range", "end": "09:00"},
		core.Data{"kind": "range", "start": "09:00", "end": "10:60"},
		core.Data{"kind": "period"}, core.Data{"kind": "period", "label": " "},
		core.Data{"kind": "period", "label": strings.Repeat("雾", 11)},
		core.Data{"kind": "period", "label": "雾川", "start": "09:00"},
	} {
		reject(t, f, createInput(core.Data{"time": invalid}), core.Invalid("time"))
	}
	for _, end := range []string{"10:00", "09:59"} {
		reject(t, f, createInput(core.Data{"time": core.Data{"kind": "range", "start": "10:00", "end": end}}),
			core.Rule("invalid_time_range"))
	}
	id := idOf(run(t, f, createInput(core.Data{"time": core.Data{"kind": "exact", "start": "10:00"}})))
	for _, bad := range []any{nil, core.Data{}, core.Data{"end": "10:01"}, core.Data{"kind": "range"},
		core.Data{"kind": "none", "start": "10:00"}, core.Data{"kind": "period", "label": nil}} {
		reject(t, f, command("patchItem", id, 1, core.Data{"time": bad}), core.Invalid("time"))
	}
}

func TestOnlyWritableFieldsAndValidScalars(t *testing.T) {
	f := fixture()
	id := idOf(run(t, f, createInput(nil)))
	for _, key := range []string{"sort", "version", "book_id", "booking_id", "attachment_ids", "id", "created_at", "updated_by_member_id", "_restored_from", strings.Repeat("团", 129)} {
		reject(t, f, createInput(core.Data{key: nil}), core.Invalid("body"))
		reject(t, f, command("patchItem", id, 1, core.Data{key: nil}), core.Invalid("body"))
	}
	reject(t, f, command("patchItem", id, 1, nil), core.Invalid("body"))
	reject(t, f, command("patchItem", id, 1, core.Data{"date": first}), core.Invalid("body"))
	reject(t, f, command("deleteItem", id, 1, core.Data{"note": "雾川"}), core.Invalid("body"))
	reject(t, f, command("moveItem", id, 1, core.Data{"date": first, "sort": "z"}), core.Invalid("body"))
	reject(t, f, command("createItem", "", 1, createInput(nil).Input), core.Invalid("If-Match"))
	badTarget := createInput(nil)
	badTarget.Target = id
	reject(t, f, badTarget, core.Invalid("item_id"))
	for key, bad := range map[string][]any{
		"title": {nil, "", "  ", 1, "星原\x00", "\xff", strings.Repeat("雾", 81)},
		"type":  {nil, "train"}, "date": {nil, "2028-02-30", "2028-2-28"},
		"note": {"", 2, strings.Repeat("星", 2001)}, "highlight": {nil, 1},
		"needs_booking": {nil, "true"}, "estimate_per_person": {nil, "false"},
	} {
		for _, value := range bad {
			reject(t, f, createInput(core.Data{key: value}), core.Invalid(key))
		}
	}
	reject(t, f, changes.Command{Name: "createItem", Input: core.Data{"date": first}}, core.Invalid("title"))
	reject(t, f, changes.Command{Name: "createItem", Input: core.Data{"title": "星原"}}, core.Invalid("date"))
	reject(t, f, createInput(core.Data{"date": "2028-03-03"}), core.Rule("date_outside_book"))
	input := core.Data{"title": strings.Repeat("雾", 80), "note": strings.Repeat("星", 2000), "highlight": true, "estimate_per_person": true}
	result := core.Object(run(t, f, command("patchItem", id, 1, input)).Body)
	for k, v := range input {
		if result[k] != v {
			t.Fatal(k)
		}
	}
}

func TestAutomaticSearchFollowsNameAndManualURLUntilCleared(t *testing.T) {
	f := fixture()
	name := "雾川 & +#星原"
	created := run(t, f, createInput(core.Data{"place": core.Data{"name": name}}))
	id := idOf(created)
	search := func(s string) string { return "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(s) }
	equalJSON(t, core.Object(created.Body)["place"], core.Data{"name": name, "address": nil, "maps_url": search(name)})
	if core.Object(itemRow(f, id).Data["place"])["maps_url"] != nil {
		t.Fatal("stored a derived URL as an override")
	}
	const manual = "https://example.invalid/maps"
	for i, tc := range []struct{ change, want core.Data }{
		{core.Data{"name": "星原", "address": "雾川"}, core.Data{"name": "星原", "maps_url": search("星原"), "address": "雾川"}},
		{core.Data{"maps_url": manual}, core.Data{"name": "星原", "maps_url": manual, "address": "雾川"}},
		{core.Data{"name": "雾川"}, core.Data{"name": "雾川", "maps_url": manual, "address": "雾川"}},
		{core.Data{"address": nil, "maps_url": nil}, core.Data{"name": "雾川", "maps_url": search("雾川"), "address": nil}},
	} {
		result := run(t, f, command("patchItem", id, int64(i+1), core.Data{"place": tc.change}))
		equalJSON(t, core.Object(result.Body)["place"], tc.want)
	}
	run(t, f, command("patchItem", id, 5, core.Data{"place": nil}))
	if get(t, f, id)["place"] != nil {
		t.Fatal("place not cleared")
	}
}

func TestPlaceAndLinksAreValidatedAndArraysReplaced(t *testing.T) {
	f := fixture()
	link := core.Data{"label": "雾川", "url": "http://example.invalid"}
	links := make([]any, 20)
	for i := range links {
		links[i] = link
	}
	id := idOf(run(t, f, createInput(core.Data{"links": links, "place": core.Data{"name": "星原"}})))
	for _, value := range []any{1, core.Data{}, core.Data{"address": ""}, core.Data{"address": strings.Repeat("雾", 501)},
		core.Data{"name": " "}, core.Data{"name": strings.Repeat("星", 121)}, core.Data{"_private": nil},
		core.Data{"maps_url": "javascript:0"}, core.Data{"maps_url": "http://@example.invalid"}} {
		reject(t, f, command("patchItem", id, 1, core.Data{"place": value}), core.Invalid("place"))
	}
	for _, value := range []any{nil, 1, append(links, link), []any{"雾川"}, []any{core.Data{"url": "https://example.invalid"}},
		[]any{fields.Merge(link, core.Data{"label": strings.Repeat("团", 81)})}, []any{fields.Merge(link, core.Data{"extra": 1})},
		[]any{fields.Merge(link, core.Data{"url": "ftp://example.invalid"})}} {
		reject(t, f, command("patchItem", id, 1, core.Data{"links": value}), core.Invalid("links"))
	}
	run(t, f, command("patchItem", id, 1, core.Data{"links": []core.Data{link}}))
	equalJSON(t, get(t, f, id)["links"], []core.Data{link})
	run(t, f, command("patchItem", id, 2, core.Data{"links": []any{}}))
	equalJSON(t, get(t, f, id)["links"], []any{})
}

func TestEstimateChecksExactBoundsAndMergedRange(t *testing.T) {
	f := fixture()
	rangeData := core.Data{"min": 0, "max": json.Number("9007199254740991"), "currency": "JPY"}
	id := idOf(run(t, f, createInput(core.Data{"estimate": rangeData})))
	equalJSON(t, get(t, f, id)["estimate"], rangeData)
	run(t, f, command("patchItem", id, 1, core.Data{"estimate": core.Data{"max": 0}}))
	equalJSON(t, get(t, f, id)["estimate"], core.Data{"min": 0, "max": 0, "currency": "JPY"})
	for _, change := range []any{1, core.Data{}, core.Data{"min": -1}, core.Data{"min": 1}, core.Data{"max": nil},
		core.Data{"max": json.Number("9007199254740992")}, core.Data{"max": json.Number("1.5")},
		core.Data{"currency": "jpy"}, core.Data{"currency": "ZZZ"}, core.Data{"_amount": 1}} {
		reject(t, f, command("patchItem", id, 2, core.Data{"estimate": change}), core.Invalid("estimate"))
	}
	run(t, f, command("patchItem", id, 2, core.Data{"estimate": nil}))
	if get(t, f, id)["estimate"] != nil {
		t.Fatal("estimate not cleared")
	}
	for _, change := range []core.Data{{"min": 0, "currency": "JPY"}, {"min": 0, "max": 1}, {"max": 1, "currency": "JPY"}} {
		reject(t, f, command("patchItem", id, 3, core.Data{"estimate": change}), core.Invalid("estimate"))
	}
}
