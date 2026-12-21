package publicbook_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v4"
)

func ticket(f *testkit.Fixture) core.Record {
	return f.Seed("item", "", core.Data{
		"date": first, "sort": "a", "type": "transport", "title": "雾川", "note": "星原", "highlight": true,
		"time":  core.Data{"kind": "range", "start": "10:00", "end": "12:00"},
		"place": core.Data{"name": "雾川", "address": "星原", "maps_url": source},
		"links": []any{core.Data{"label": "雾川", "url": source}},
		"transport": core.Data{
			"from": "雾川", "to": "星原", "service": "示例之旅", "number": "1", "depart_time": "10:00", "arrive_time": "12:00",
			"pax": 2, "seat_class": "private", "reservation_no": "private", "seats": "private", "pickup": "private",
			"fare": amount(100, "JPY"), "booking_rule": "private",
		},
		"participant_ids": []any{f.Actor.MemberID}, "needs_booking": true, "booking_id": core.NewID(),
		"attachment_ids": []any{core.NewID()}, "estimate": core.Data{"min": 100, "max": 200, "currency": "JPY"},
	})
}

func hotel(f *testkit.Fixture) core.Record {
	return f.Seed("item", "", core.Data{
		"date": first, "sort": "b", "title": "星原", "type": "stay", "note": "雾川", "time": core.Data{"kind": "exact", "start": "15:00"},
		"place": core.Data{"name": "星原", "address": "雾川", "maps_url": source + "stay"},
		"links": []any{core.Data{"label": "星原", "url": source + "private"}},
		"stay": core.Data{"check_in_date": first, "check_out_date": last, "room": "private", "guests": 2,
			"confirmation_no": "private", "check_in_time": "16:00", "check_out_time": "11:00"},
	})
}

func addDay(f *testkit.Fixture, trip, stay string) {
	f.Seed("day", first, core.Data{"title": "星原", "city": "雾川", "drift": 3})
	f.Seed("leg", "", core.Data{"date": first, "from_item_id": trip, "to_item_id": stay, "mode": "jr", "minutes": 50, "line": "雾川",
		"note": "雾川", "maps_url": source + "private", "cost": amount(20, "JPY"), "cost_per_person": true})
	f.Seed("leg", "", core.Data{"date": first, "from_item_id": nil, "to_item_id": trip, "mode": "walk", "minutes": nil,
		"note": nil, "maps_url": source + "stay"})
	f.Seed("journal", "", core.Data{"member_id": f.Actor.MemberID, "date": first, "body_md": "private"})
	f.Seed("booking", "", core.Data{"item_id": trip, "title": "private", "confirmation_no": "private", "paid": amount(20, "JPY")})
	f.Seed("invite", "", core.Data{"_digest": "private"})
	f.Seed("page", "", core.Data{"kind": "original", "title": "private", "body_md": "private", "sort": "0"})
	f.Seed("page", "", core.Data{"kind": "future", "title": "private", "body_md": "private", "sort": "0"})
	f.Seed("member", "", core.Data{"status": "left", "name": "团团", "color": 3, "order": 4})
	f.Seed("member", "", core.Data{"status": "removed", "name": "团团", "color": 4, "order": 5})
	for _, role := range []string{"voucher", "receipt", "inbox"} {
		f.Seed("attachment", "", core.Data{"visibility": "book", "role": role, "target": core.Data{"type": "item", "id": trip}, "filename": "private"})
	}
}

func addExtension(value any) {
	if d := core.Object(value); d != nil {
		for _, child := range d {
			addExtension(child)
		}
		d["future_field"] = "private"
	}
	if a, ok := value.([]any); ok {
		for _, child := range a {
			addExtension(child)
		}
	}
}

func TestDefaultProjectionAllowlistAtEveryLevel(t *testing.T) {
	f := fixture()
	stay, trip := hotel(f), ticket(f)
	addDay(f, trip.ID, stay.ID)
	extra := f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "order": 2, "color": 1, "claimed": false, "avatar_url": source})
	revise(f, core.Key{Kind: "member", ID: f.Actor.MemberID}, func(r *core.Record) { r.Data["order"] = 3 })
	b := f.Seed("page", "", core.Data{"kind": "page", "title": "雾川", "body_md": "", "sort": "b", "pinned_date": nil})
	a := f.Seed("page", "", core.Data{"kind": "page", "title": "星原", "body_md": "# 雾川", "sort": "a", "pinned_date": first})
	for _, bad := range []string{"private", "deleted", "foreign"} {
		p := f.Seed("page", "", core.Data{"kind": "page", "title": "private", "body_md": "private", "sort": "c"})
		switch bad {
		case "private":
			p.PrivateTo = f.Actor.UserID
		case "deleted":
			p.DeletedAt = &f.Now
		case "foreign":
			p.BookID = core.NewID()
		}
		f.Image.Records[p.Key] = p
	}
	expense(f, "food", 42, "CNY", "pending_customs", 5)
	addPhoto(f, "item", stay.ID, "own")
	addPhoto(f, "book", f.BookID, "external")
	for _, r := range f.Image.Records {
		addExtension(r.Data)
	}
	got, files := project(t, f, "live", nil)
	if len(files) != 0 {
		t.Fatal("hidden photos entered the readable file map")
	}
	want := core.Data{
		"title": "示例之旅", "start_date": first, "end_date": last, "local_currency": "JPY", "settle_currency": "CNY", "timezone": "Asia/Tokyo",
		"mode": "live", "final_set_at": nil, "cover_photo": nil, "spending": nil, "tax_refunds": nil,
		"members": []core.Data{{"id": extra.ID, "name": "小禾", "color": 1}, {"id": f.Actor.MemberID, "name": "阿树", "color": 0}},
		"pages": []core.Data{
			{"id": a.ID, "title": "星原", "body_md": "# 雾川", "pinned_date": first},
			{"id": b.ID, "title": "雾川", "body_md": "", "pinned_date": nil},
		},
		"days": expectedDays(trip.ID, stay.ID),
	}
	equalJSON(t, got, want)
	invalidFlags, _ := project(t, f, "live", core.Data{"stay_names": "true", "external_photos": 1, "ledger": 1, "tax_refunds": "true", "journals": true})
	equalJSON(t, invalidFlags, want)
}

func expectedDays(trip, stay string) []core.Data {
	empty := func(date string, hidden bool) core.Data {
		return core.Data{"date": date, "city": nil, "title": nil, "photo": nil, "items": []any{}, "legs": []any{}, "journals": []any{}, "stay_title": nil, "stay_withheld": hidden}
	}
	day := empty(first, true)
	day["city"], day["title"] = "雾川", "星原"
	day["items"] = []core.Data{
		{"id": trip, "type": "transport", "time": core.Data{"kind": "range", "start": "10:00", "end": "12:00"},
			"title": "雾川", "note": "星原", "highlight": true, "withheld": false, "photo": nil, "stay": nil,
			"place":     core.Data{"name": "雾川", "address": "星原", "maps_url": source},
			"links":     []any{core.Data{"label": "雾川", "url": source}},
			"transport": core.Data{"from": "雾川", "to": "星原", "service": "示例之旅", "number": "1", "depart_time": "10:00", "arrive_time": "12:00"}},
		{"id": stay, "type": "stay", "time": core.Data{"kind": "exact", "start": "15:00"},
			"title": nil, "note": nil, "highlight": false, "withheld": true, "photo": nil, "transport": nil,
			"place": nil, "links": []any{}, "stay": core.Data{"check_in_date": first, "check_out_date": last}},
	}
	day["legs"] = []core.Data{
		{"from_item_id": nil, "to_item_id": trip, "mode": "walk", "minutes": nil, "note": nil},
		{"from_item_id": trip, "to_item_id": stay, "mode": "train", "minutes": 50, "line": "雾川", "note": "雾川"},
	}
	return []core.Data{day, empty(second, true), empty(last, false)}
}

func TestStayOptInRevealsOnlyPublicFields(t *testing.T) {
	f := fixture()
	stay := hotel(f)
	photo := addPhoto(f, "item", stay.ID, "own")
	addExtension(stay.Data)
	got, files := project(t, f, "live", core.Data{"stay_names": true})
	days := list(t, got, "days")
	if len(files) != 1 || files[photo.ID].ID != photo.ID || days[0]["stay_title"] != "星原" || days[1]["stay_title"] != "星原" ||
		days[0]["stay_withheld"] != false || days[1]["stay_withheld"] != false || days[2]["stay_title"] != nil {
		t.Fatal("wrong night or photo projection")
	}
	equalJSON(t, list(t, days[0], "items"), []core.Data{{
		"id": stay.ID, "type": "stay", "title": "星原", "time": core.Data{"kind": "exact", "start": "15:00"},
		"note": "雾川", "highlight": false, "withheld": false, "photo": expectedPhoto(photo.ID, "own"), "transport": nil,
		"place": core.Data{"name": "星原", "address": "雾川", "maps_url": source + "stay"},
		"links": []any{core.Data{"label": "星原", "url": source + "private"}},
		"stay":  core.Data{"check_in_date": first, "check_out_date": last},
	}})
}

func TestMalformedValuesCannotCarryNestedObjectsOrInvalidLinks(t *testing.T) {
	f := fixture()
	trip := ticket(f)
	d := trip.Data
	bad := core.Data{"secret": "private"}
	d["note"], d["highlight"], d["stay"] = bad, bad, bad
	d["time"] = core.Data{"kind": "range", "start": "24:00", "end": "12:00"}
	d["links"] = []any{bad, core.Data{"label": bad, "url": source}, core.Data{"label": "雾川", "url": "file:///private"},
		core.Data{"label": "雾川", "url": "https://[bad:bad]/"}, core.Data{"label": "星原", "url": "https://[fe80::1%25private]/"},
		core.Data{"label": "雾川", "url": "https://private@example.org/"}, core.Data{"label": "雾川", "url": source}}
	d["place"] = core.Data{"name": "雾川", "address": bad, "maps_url": "javascript:private"}
	tr := core.Object(d["transport"])
	tr["number"], tr["depart_time"], tr["arrive_time"] = bad, "12:60", bad
	f.Seed("day", first, core.Data{"title": bad, "city": strings.Repeat("雾", 41)})
	f.Seed("item", "", core.Data{"title": "private", "type": "future", "date": first})
	f.Seed("item", "", core.Data{"title": bad, "type": "sight", "date": first})
	f.Seed("leg", "", core.Data{"date": first, "from_item_id": trip.ID, "to_item_id": nil, "mode": "walk", "note": bad, "minutes": -1})
	f.Seed("leg", "", core.Data{"date": first, "from_item_id": nil, "to_item_id": trip.ID, "mode": "stay"})
	f.Seed("leg", "", core.Data{"date": first, "from_item_id": nil, "to_item_id": core.NewID(), "mode": "walk"})
	f.Seed("page", "", core.Data{"kind": "page", "title": "星原", "body_md": bad})
	f.Seed("page", "", core.Data{"kind": "page", "title": "星原", "body_md": strings.Repeat("雾", 65537)})
	book, _ := project(t, f, "live", nil)
	day := list(t, book, "days")[0]
	if day["city"] != nil || day["title"] != nil || len(list(t, book, "pages")) != 0 {
		t.Fatal("invalid day or page included")
	}
	equalJSON(t, list(t, day, "legs"), []core.Data{{"from_item_id": trip.ID, "to_item_id": nil, "mode": "walk", "minutes": nil, "note": nil}})
	equalJSON(t, list(t, day, "items"), []core.Data{{
		"id": trip.ID, "type": "transport", "time": core.Data{"kind": "none"}, "title": "雾川", "note": nil,
		"place": core.Data{"name": "雾川", "address": nil, "maps_url": nil}, "links": []any{core.Data{"label": "雾川", "url": source}},
		"transport": core.Data{"from": "雾川", "to": "星原", "service": "示例之旅", "number": nil, "depart_time": nil, "arrive_time": nil},
		"stay":      nil, "highlight": false, "withheld": false, "photo": nil,
	}})
}

func TestOnlyCompleteTransportAndStayDetailsAndBoundedLinks(t *testing.T) {
	f := fixture()
	trip, stay := ticket(f), hotel(f)
	core.Object(trip.Data["transport"])["service"] = []any{"private"}
	core.Object(trip.Data["place"])["maps_url"] = nil
	core.Object(stay.Data["stay"])["check_out_date"] = "2026-12-32"
	var links []any
	for range 21 {
		links = append(links, core.Data{"label": "星原", "url": source})
	}
	trip.Data["links"] = links
	body, _ := project(t, f, "live", core.Data{"stay_names": true})
	day := list(t, body, "days")[0]
	items := list(t, day, "items")
	if items[0]["transport"] != nil || items[1]["stay"] != nil || day["stay_title"] != nil || len(list(t, items[0], "links")) != 20 {
		t.Fatal("invalid details or excess links included")
	}
	if core.Object(items[0]["place"])["maps_url"] != "https://www.google.com/maps/search/?api=1&query=%E9%9B%BE%E5%B7%9D" {
		t.Fatal("missing public place search")
	}
}

// Exercise actual wire values against the closed schema, including armed
// and disarmed options and each discriminated time variant.
func TestProjectionMatchesOpenAPI(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/contract/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = yaml.Load(raw, &doc); err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	const uri = "urn:travelpaper:openapi"
	if err = c.AddResource(uri, core.Clone(doc)); err != nil {
		t.Fatal(err)
	}
	schema, err := c.Compile(uri + "#/components/schemas/PublicBook")
	if err != nil {
		t.Fatal(err)
	}
	f := fixture()
	r, s := ticket(f), hotel(f)
	addDay(f, r.ID, s.ID)
	f.Seed("item", "", core.Data{"date": second, "sort": "a", "type": "food", "title": "雾川", "time": core.Data{"kind": "period", "label": "星原"}})
	f.Seed("item", "", core.Data{"date": second, "sort": "b", "type": "sight", "title": "星原", "time": core.Data{"kind": "none"}})
	f.Seed("page", "", core.Data{"kind": "page", "title": "雾川", "body_md": "# 星原", "sort": "a"})
	addPhoto(f, "day", second, "own")
	own := addPhoto(f, "day", last, "own")
	credit := core.Object(own.Data["photo"])
	credit["source_url"] = nil
	addPhoto(f, "book", f.BookID, "external")
	addPhoto(f, "item", s.ID, "external")
	addPhoto(f, "item", r.ID, "ai_generated")
	expense(f, "food", 123, "CNY", "", 0)
	for _, r := range f.Image.Records {
		addExtension(r.Data)
	}
	finalize(t, f)
	for _, mode := range []string{"live", "final"} {
		for flags := range 16 {
			include := core.Data{"stay_names": flags&1 != 0, "external_photos": flags&2 != 0, "ledger": flags&4 != 0, "tax_refunds": flags&8 != 0}
			book, _ := project(t, f, mode, include)
			if list(t, book, "days")[2]["photo"] == nil {
				t.Fatalf("%s flags %d: omitted own photo with nullable credit", mode, flags)
			}
			data, marshalErr := json.Marshal(book)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			var value any
			if err = core.Decode(data, &value); err != nil {
				t.Fatal(err)
			}
			if err = schema.Validate(value); err != nil {
				t.Fatalf("%s flags %d: %v", mode, flags, err)
			}
		}
	}
}

func TestPublicRoutesUseCommonModesAndOnlyIncludeValidLines(t *testing.T) {
	for raw, mode := range map[string]string{"subway": "metro", "jr": "train", "shinkansen": "high_speed_rail",
		"metro": "metro", "flight": "flight", "tram": "tram", "car": "car", "bike": "bike", "ferry": "ferry"} {
		t.Run(raw, func(t *testing.T) {
			f := fixture()
			r := ticket(f)
			leg := f.Seed("leg", "", core.Data{"date": first, "from_item_id": nil, "to_item_id": r.ID, "mode": raw, "line": "星原"})
			finalize(t, f)
			for _, source := range []string{"live", "final"} {
				body, _ := project(t, f, source, nil)
				got := list(t, list(t, body, "days")[0], "legs")
				equalJSON(t, got, []core.Data{{"from_item_id": nil, "to_item_id": r.ID, "mode": mode, "line": "星原", "minutes": nil, "note": nil}})
			}
			for _, line := range []any{nil, " ", strings.Repeat("雾", 101), core.Data{"source": "星原"}} {
				revise(f, leg.Key, func(r *core.Record) { r.Data["line"] = line })
				body, _ := project(t, f, "live", nil)
				if _, ok := list(t, list(t, body, "days")[0], "legs")[0]["line"]; ok {
					t.Fatalf("published malformed line %#v", line)
				}
			}
		})
	}
}
