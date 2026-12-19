package contract_test

import (
	"net/url"
	"strings"
	"testing"
)

func operation(t *testing.T, d document, path, method string) object {
	t.Helper()
	routes := obj(t, d.root["paths"])
	return obj(t, obj(t, routes["/api/v1/books/{book_id}"+path])[method])
}

func mediaType(t *testing.T, response any) object {
	t.Helper()
	return obj(t, obj(t, obj(t, response)["content"])["application/json"])
}

func dayDetail(t *testing.T, d document) object {
	t.Helper()
	responses := obj(t, operation(t, d, "/days/{date}", "get")["responses"])
	return obj(t, mediaType(t, responses["200"])["example"])
}

func namedExample(t *testing.T, message any, name string) object {
	t.Helper()
	examples := obj(t, mediaType(t, message)["examples"])
	return obj(t, obj(t, examples[name])["value"])
}

func TestLegUpdateExampleKeepsOmittedMap(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/legs", "put")
	input := namedExample(t, op["requestBody"], "minutesOnly")
	after := namedExample(t, obj(t, op["responses"])["200"], "minutesOnly")
	if _, sent := input["maps_url"]; sent {
		t.Fatal("the route editor omits maps_url")
	}
	legs, ok := dayDetail(t, d)["legs"].([]any)
	if !ok {
		t.Fatal("missing sample legs")
	}
	var before object
	for _, raw := range legs {
		if leg := obj(t, raw); leg["id"] == after["id"] {
			before = leg
		}
	}
	if before == nil || before["minutes"] == input["minutes"] || after["minutes"] != input["minutes"] {
		t.Fatal("expected editing the duration of an existing leg")
	}
	if before["maps_url"] == nil || before["maps_url"] != after["maps_url"] {
		t.Fatal("the omitted route link did not survive the edit")
	}
	// Defaults for create only must not be injected into an update.
	props := obj(t, obj(t, obj(t, obj(t, d.root["components"])["schemas"])["LegUpsert"])["properties"])
	if _, ok := obj(t, props["cost_per_person"])["default"]; ok {
		t.Error("a shared PUT default would overwrite the existing fare flag")
	}
}

func TestLegExplicitNullClearsOverrideWhenOriginHasNoPlace(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/legs", "put")
	input := namedExample(t, op["requestBody"], "clearOverride")
	after := namedExample(t, obj(t, op["responses"])["200"], "clearOverride")
	for _, leg := range []object{input, after} {
		if link, present := leg["maps_url"]; !present || link != nil {
			t.Error("clearing the manual link without an origin place must give null")
		}
	}
	items, ok := dayDetail(t, d)["items"].([]any)
	if ok {
		for _, item := range items {
			if origin := obj(t, item); origin["id"] == input["from_item_id"] && origin["place"] == nil {
				return
			}
		}
	}
	t.Fatal("need a leg whose origin has no place")
}

func TestLegMustHaveAtLeastOneItineraryEndpoint(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/legs", "put")
	leg := obj(t, mediaType(t, obj(t, op["responses"])["201"])["example"])
	for _, key := range []string{"Leg", "LegUpsert"} {
		if key == "LegUpsert" {
			for _, field := range []string{"version", "id", "book_id", "created_at", "updated_at", "updated_by_member_id"} {
				delete(leg, field)
			}
		}
		to := leg["to_item_id"]
		leg["from_item_id"] = nil
		d.check(t, schemas+key, leg)
		leg["to_item_id"] = nil
		d.reject(t, schemas+key, leg, "", "not")
		leg["to_item_id"] = to
	}
}

func TestDirectionsExamplesHaveBothEndpoints(t *testing.T) {
	d := load(t)
	var links int
	walk(d.root, "#", func(m object, path string) {
		if m["schema"] == nil {
			return
		}
		for _, sample := range samples(t, m) {
			walk(sample, path, func(item object, where string) {
				s, ok := item["maps_url"].(string)
				if !ok || !strings.Contains(s, "/maps/dir/") {
					return
				}
				links++
				u, err := url.Parse(s)
				if err != nil || u.Query().Get("origin") == "" || u.Query().Get("destination") == "" {
					t.Errorf("directions need both endpoints at %s", where)
				}
			})
		}
	})
	if links == 0 {
		t.Error("no directions in the travel examples")
	}
}

func TestItemTypeSwitchRequiresClearingIncompatibleDetails(t *testing.T) {
	d := load(t)
	items, ok := dayDetail(t, d)["items"].([]any)
	if !ok {
		t.Fatal("missing sample itinerary")
	}
	found := map[string]bool{}
	for _, v := range items {
		item := obj(t, v)
		kind, ok := item["type"].(string)
		if !ok || (kind != "stay" && kind != "transport") || item[kind] == nil {
			continue
		}
		found[kind] = true
		d.check(t, schemas+"Item", item)
		item["unexpected"] = true
		d.reject(t, schemas+"Item", item, "/unexpected", "unevaluatedProperties")
		delete(item, "unexpected")
		item["type"] = "sight"
		d.reject(t, schemas+"Item", item, "", "not")
		patch := object{"type": "sight", kind: nil}
		d.check(t, schemas+"ItemPatch", patch)
		item[kind] = nil
		d.check(t, schemas+"Item", item)
	}
	if !found["stay"] || !found["transport"] {
		t.Error("need complete stay and transport examples")
	}
	responses := obj(t, operation(t, d, "/items/{item_id}", "patch")["responses"])
	r, _ := d.resolve(t, obj(t, responses["422"]), "")
	example := obj(t, mediaType(t, r)["example"])
	if obj(t, obj(t, example["error"])["details"])["rule"] != "item_type_details_mismatch" {
		t.Error("expected item_type_details_mismatch for a stale subobject")
	}
}

func TestItemCreateDetailsHaveMatchingTypes(t *testing.T) {
	d := load(t)
	for kind, detail := range map[string]object{
		"stay":      {"check_in_date": "2026-12-30", "check_out_date": "2027-01-01"},
		"transport": {"from": "雾川", "to": "星原", "service": "列车", "pax": 3},
	} {
		t.Run(kind, func(t *testing.T) {
			input := object{"date": "2026-12-30", "title": "前往星原山庄", "type": kind, kind: detail}
			d.check(t, schemas+"ItemCreate", input)
			input["type"] = "sight"
			d.reject(t, schemas+"ItemCreate", input, "", "not")
			delete(input, "type")
			d.reject(t, schemas+"ItemCreate", input, "", "not")
			input[kind] = nil
			d.check(t, schemas+"ItemCreate", input)
			input["sort"] = "manual"
			d.reject(t, schemas+"ItemCreate", input, "", "additionalProperties")
		})
	}
}
