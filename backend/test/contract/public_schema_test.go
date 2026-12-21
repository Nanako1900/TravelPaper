package contract_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

const (
	publicSchemaMemberID = "0195f000-0000-7000-8000-000000000101"
	publicSchemaItemID   = "0195f000-0000-7000-8000-000000000201"
	publicSchemaStayID   = "0195f000-0000-7000-8000-000000000202"
	publicSchemaPhotoID  = "0195f000-0000-7000-8000-000000000301"
	publicSchemaPhotos   = "/api/v1/public/books/"
)

// Both columns are required on the wire. A present null is distinct from
// omitting a field, even when the corresponding share option is disabled.
func TestPublicBookSchemaAllowlist(t *testing.T) {
	d := load(t)
	models := obj(t, obj(t, d.root["components"])["schemas"])
	for _, tc := range []struct{ model, nonNull, nullable string }{
		{"PublicBook", "title start_date end_date timezone local_currency settle_currency mode members days pages", "final_set_at cover_photo spending tax_refunds"},
		{"PublicMember", "id name color", ""},
		{"PublicPhoto", "url source_name origin", "source_url"},
		{"PublicDay", "date stay_withheld items legs journals", "city title stay_title photo"},
		{"PublicItem", "id time type links highlight withheld undecided?", "title note place transport stay photo"},
		{"PublicLink", "label url", ""},
		{"PublicPlace", "name", "address maps_url"},
		{"PublicTransport", "from to service", "number depart_time arrive_time"},
		{"PublicStay", "check_in_date check_out_date", ""},
		{"PublicLeg", "mode", "from_item_id to_item_id minutes note line?"},
		{"PublicPage", "id title body_md", "pinned_date"},
		{"PublicSpending", "total per_person by_category", ""},
		{"PublicSpendingCategory", "category actual", ""},
		{"PublicTaxRefunds", "pending_customs customs_confirmed refunded", ""},
		{"Money", "amount currency", ""},
	} {
		t.Run(tc.model, func(t *testing.T) {
			model := obj(t, models[tc.model])
			if model["type"] != "object" || model["additionalProperties"] != false {
				t.Fatal("public projection must be a closed object")
			}
			checkFields(t, d, model, strings.Fields(tc.nonNull+" "+tc.nullable))
			fields := schemas + tc.model + "/properties/"
			for key := range strings.FieldsSeq(tc.nonNull) {
				d.reject(t, fields+strings.TrimSuffix(key, "?"), nil, "", "type")
			}
			for key := range strings.FieldsSeq(tc.nullable) {
				d.check(t, fields+strings.TrimSuffix(key, "?"), nil)
			}
		})
	}
}

func TestPublicTimeVariants(t *testing.T) {
	d := load(t)
	models := obj(t, obj(t, d.root["components"])["schemas"])
	arms, _ := obj(t, models["PublicItemTime"])["oneOf"].([]any)
	samples := map[string]object{
		"none":   {"kind": "none"},
		"exact":  {"kind": "exact", "start": "10:00"},
		"range":  {"kind": "range", "start": "10:00", "end": "12:00"},
		"period": {"kind": "period", "label": "雾川"},
	}
	for _, arm := range arms {
		m := obj(t, arm)
		kind, _ := obj(t, obj(t, m["properties"])["kind"])["const"].(string)
		sample := samples[kind]
		if m["additionalProperties"] != false || m["type"] != "object" || sample == nil {
			t.Fatalf("unexpected or open time variant %q", kind)
		}
		checkFields(t, d, m, slices.Sorted(maps.Keys(sample)))
		delete(samples, kind)
		const path = schemas + "PublicItem/properties/time"
		d.check(t, path, sample)
		for key := range sample {
			invalid := maps.Clone(sample)
			invalid[key] = nil
			d.reject(t, path, invalid, "/"+key, "type")
		}
		sample["reservation_no"] = "星原"
		d.reject(t, path, sample, "", "additionalProperties")
	}
	if len(samples) != 0 {
		t.Errorf("missing time variants %v", slices.Sorted(maps.Keys(samples)))
	}
}

func publicSchemaPhoto() object {
	return object{
		"url":         publicSchemaPhotos + strings.Repeat("A", 40) + "_-A/photos/" + publicSchemaPhotoID,
		"source_name": "雾川", "source_url": "https://example.org/", "origin": "own",
	}
}

func publicSchemaBook() object {
	money := func(amount int) object { return object{"amount": amount, "currency": "CNY"} }
	item := object{
		"id": publicSchemaItemID, "type": "transport", "title": "示例之旅", "note": "星原",
		"time":  object{"kind": "range", "start": "10:00", "end": "12:00"},
		"links": []any{object{"label": "雾川", "url": "https://example.org/"}},
		"place": object{"name": "星原", "address": "雾川", "maps_url": "https://example.org/"},
		"transport": object{"from": "雾川", "to": "星原", "service": "示例之旅",
			"number": "1", "depart_time": "10:00", "arrive_time": "12:00"},
		"stay": nil, "highlight": true, "withheld": false, "photo": publicSchemaPhoto(),
	}
	stay := object{
		"id": publicSchemaStayID, "type": "stay", "time": object{"kind": "none"},
		"title": nil, "note": nil, "place": nil, "links": []any{}, "photo": nil,
		"highlight": false, "withheld": true, "transport": nil,
		"stay": object{"check_in_date": "2026-12-28", "check_out_date": "2026-12-29"},
	}
	leg := object{"from_item_id": publicSchemaItemID, "to_item_id": publicSchemaStayID, "mode": "walk", "minutes": 10, "note": "星原"}
	day := object{
		"date": "2026-12-28", "city": "雾川", "title": "示例之旅", "stay_title": nil, "stay_withheld": true,
		"photo": publicSchemaPhoto(), "items": []any{item, stay}, "legs": []any{leg}, "journals": []any{},
	}
	last := object{
		"date": "2026-12-29", "city": nil, "title": nil, "stay_title": nil, "stay_withheld": false,
		"photo": nil, "items": []any{}, "legs": []any{}, "journals": []any{},
	}
	page := object{"id": "0195f000-0000-7000-8000-000000000401", "title": "示例之旅", "body_md": "雾川", "pinned_date": "2026-12-28"}
	return object{
		"title": "示例之旅", "start_date": day["date"], "end_date": last["date"], "timezone": "UTC",
		"settle_currency": "CNY", "local_currency": "CNY", "mode": "live", "final_set_at": nil,
		"members":     []any{object{"id": publicSchemaMemberID, "name": "阿树", "color": 0}},
		"cover_photo": publicSchemaPhoto(), "days": []any{day, last}, "pages": []any{page},
		"spending": object{"total": money(100), "per_person": money(100),
			"by_category": []any{object{"category": "transport", "actual": money(100)}}},
		"tax_refunds": object{"pending_customs": money(0), "customs_confirmed": money(0), "refunded": money(0)},
	}
}

// Validate from PublicBook so a missing reference inside a list or nullable
// property also breaks the test.
func TestPublicBookRejectsPrivateAndMissingFieldsAtEveryLevel(t *testing.T) {
	d := load(t)
	const path = schemas + "PublicBook"
	book := publicSchemaBook()
	d.check(t, path, book)
	private := map[string]string{
		"":                          "book_id version me baseline expenses balances transfers rates bookings attachments inbox changes token",
		"/members/0":                "claimed avatar_url user_id _user_id status order",
		"/cover_photo":              "id attachment_id urls filename uploaded_by_member_id updated_by_member_id taken_at _object _digest author license",
		"/days/0":                   "stay_item_id photo_id photo_ids drift",
		"/days/0/items/0":           "participant_ids estimate needs_booking booking_id attachment_ids cover_photo_id candidates chosen_candidate_id decide_by",
		"/days/0/items/0/transport": "seat_class pax fare booking_rule reservation_no seats pickup",
		"/days/0/items/1/stay":      "room guests check_in_time check_out_time confirmation_no",
		"/days/0/legs/0":            "maps_url cost cost_per_person",
		"/pages/0":                  "kind sort updated_by_member_id",
		"/spending":                 "expenses by_member",
		"/spending/by_category/0":   "estimate",
		"/tax_refunds":              "groups passport_member_id",
	}
	walk(book, "", func(row object, at string) {
		t.Run("book"+at, func(t *testing.T) {
			for key := range strings.FieldsSeq("future_field " + private[at]) {
				row[key] = "星原"
				d.reject(t, path, book, at, "additionalProperties")
				delete(row, key)
			}
			for _, key := range slices.Sorted(maps.Keys(row)) {
				value := row[key]
				delete(row, key)
				d.reject(t, path, book, at, "required")
				row[key] = value
			}
		})
		delete(private, at)
	})
	if len(private) != 0 {
		t.Errorf("unexercised public paths %v", slices.Sorted(maps.Keys(private)))
	}
}

func TestPublicBookWithholdingAndJournals(t *testing.T) {
	d := load(t)
	const path = schemas + "PublicBook"
	book := publicSchemaBook()
	d.check(t, path, book)
	days, _ := book["days"].([]any)
	day := obj(t, days[0])
	items, _ := day["items"].([]any)
	item, stay := obj(t, items[0]), obj(t, items[1])
	for _, tc := range []struct{ key, keyword string }{
		{"title", "type"}, {"note", "type"}, {"links", "maxItems"}, {"photo", "type"},
		{"place", "type"}, {"type", "const"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			original := stay[tc.key]
			stay[tc.key] = item[tc.key]
			d.reject(t, path, book, "/days/0/items/1/"+tc.key, tc.keyword)
			stay[tc.key] = original
		})
	}
	stay["transport"] = item["transport"]
	d.reject(t, path, book, "/days/0/items/1", "not")
	stay["transport"] = nil
	item["stay"] = stay["stay"]
	d.reject(t, path, book, "/days/0/items/0", "not")
	item["stay"] = nil
	day["stay_title"] = "星原"
	d.reject(t, path, book, "/days/0/stay_title", "type")
	day["stay_withheld"], stay["withheld"] = false, false
	d.reject(t, path, book, "/days/0/items/1/title", "type")
	stay["title"] = "星原"
	d.check(t, path, book)
	day["journals"] = []any{object{"member_id": publicSchemaMemberID, "body_md": "示例之旅"}}
	d.reject(t, path, book, "/days/0/journals", "const")
	models := obj(t, obj(t, d.root["components"])["schemas"])
	props := obj(t, obj(t, models["PublicDay"])["properties"])
	if obj(t, props["journals"])["maxItems"] != 0.0 {
		t.Error("journals must have maxItems 0 even for clients ignoring const")
	}
}

func TestPublicBookModeAndTotals(t *testing.T) {
	d := load(t)
	const path = schemas + "PublicBook"
	book := publicSchemaBook()
	d.check(t, path, book)
	models := obj(t, obj(t, d.root["components"])["schemas"])
	for name, fields := range map[string]string{
		"PublicSpending":         "total per_person",
		"PublicSpendingCategory": "actual",
		"PublicTaxRefunds":       "pending_customs customs_confirmed refunded",
	} {
		props := obj(t, obj(t, models[name])["properties"])
		for key := range strings.FieldsSeq(fields) {
			if ref := obj(t, props[key])["$ref"]; ref != schemas+"Money" {
				t.Errorf("%s.%s must reference Money, got %v", name, key, ref)
			}
		}
	}
	for _, key := range []string{"spending", "tax_refunds"} {
		off := maps.Clone(book)
		off[key] = nil
		d.check(t, path, off)
	}
	book["cover_photo"], book["spending"], book["tax_refunds"] = nil, nil, nil
	d.check(t, path, book)
	book["mode"] = "final"
	d.reject(t, path, book, "/final_set_at", "type")
	book["final_set_at"] = "2026-12-20T01:02:03Z"
	d.check(t, path, book)
	book["mode"] = "live"
	d.reject(t, path, book, "/final_set_at", "type")
}

func TestPublicPhotoRequiresTokenScopedPath(t *testing.T) {
	d := load(t)
	const path = schemas + "PublicPhoto"
	photo := publicSchemaPhoto()
	d.check(t, path, photo)
	for _, origin := range []string{"external", "ai_generated"} {
		photo["origin"] = origin
		d.reject(t, path, photo, "/origin", "const")
	}
	photo["source_url"] = nil
	photo["origin"] = "own"
	d.check(t, path, photo)
	photo["source_url"] = "http://example.org/"
	d.reject(t, path, photo, "/source_url", "pattern")
	photo["source_url"] = "https://example.org/"
	url, _ := photo["url"].(string)
	for _, invalid := range []string{
		"https://example.org" + url, "/api/v1/books/" + publicSchemaMemberID + "/attachments/" + publicSchemaPhotoID + "/content",
		url + "?q=1", url + "#x", url + "/", strings.Replace(url, "/photos/", "/images/", 1),
		strings.Replace(url, "_-A", "_-", 1), strings.Replace(url, "_-A", "_-AA", 1),
		strings.Replace(url, "_-A", "_+A", 1), strings.Replace(url, "_-A", "_-=", 1),
		strings.Replace(url, "-7000-", "-4000-", 1), strings.Replace(url, "-8000-", "-0000-", 1),
	} {
		photo["url"] = invalid
		d.reject(t, path, photo, "/url", "pattern")
	}
}

func TestPublicBookNestedValueConstraints(t *testing.T) {
	d := load(t)
	const path = schemas + "PublicBook"
	book := publicSchemaBook()
	d.check(t, path, book)
	rows := map[string]object{}
	walk(book, "", func(row object, at string) { rows[at] = row })
	for _, tc := range []struct {
		at, key string
		bad     any
		keyword string
	}{
		{"/days/0/items/0/time", "start", "24:00", "pattern"},
		{"/days/0/items/0/links/0", "url", "file:///example", "pattern"},
		{"/days/0/items/0/place", "maps_url", "data:,example", "pattern"},
		{"/days/0/items/0/transport", "depart_time", "12:60", "pattern"},
		{"/days/0/items/1/stay", "check_in_date", "2026-02-29", "format"},
		{"/days/0/legs/0", "minutes", -1, "minimum"},
		{"/days/0/legs/0", "mode", "stay", "enum"},
		{"/spending/total", "amount", 1.5, "type"},
		{"/spending/by_category/0", "category", "walk", "enum"},
		{"/tax_refunds/refunded", "currency", "cny", "pattern"},
		{"/pages/0", "body_md", strings.Repeat("雾", 65537), "maxLength"},
	} {
		row := rows[tc.at]
		original, ok := row[tc.key]
		if !ok {
			t.Fatalf("missing public fixture field %s/%s", tc.at, tc.key)
		}
		row[tc.key] = tc.bad
		d.reject(t, path, book, tc.at+"/"+tc.key, tc.keyword)
		row[tc.key] = original
	}
}
