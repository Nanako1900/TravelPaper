// Package catalog describes the TravelPaper tools and maps them onto the
// same authorized queries and change commands as the web application.
package catalog

import (
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Tool is a data-free description suitable for MCP discovery.
type Tool struct {
	Name, Description     string
	Input                 core.Data
	ReadOnly, Destructive bool
}

// Keep the discovery schemas self-contained. No external references, dynamic
// user content or file reads are needed to list or validate these tools.
var (
	id             = core.Data{"type": "string", "format": "uuid", "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$"}
	date           = core.Data{"type": "string", "format": "date", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$", "description": "Local date in the book's time zone."}
	clockTime      = core.Data{"type": "string", "pattern": "^([01][0-9]|2[0-3]):[0-5][0-9]$"}
	currency       = core.Data{"type": "string", "pattern": "^[A-Z]{3}$", "description": "ISO 4217 code."}
	httpURL        = core.Data{"type": "string", "maxLength": 2048, "pattern": "^https?://[^/\\s?#]+[^\\s]*$"}
	boolean        = core.Data{"type": "boolean"}
	version        = integer(1, 999999999999999)
	initialVersion = integer(0, 999999999999999)
	category       = enum("transport", "stay", "food", "sight", "shop", "other")
	bookingStatus  = enum("todo", "booked", "dropped")
	refundStatus   = enum("pending_customs", "customs_confirmed", "refunded", "failed")
	markdown       = core.Data{"type": "string", "maxLength": 65536}
)

func text(limit int) core.Data {
	return core.Data{"type": "string", "minLength": 1, "maxLength": limit}
}
func nonblank(limit int) core.Data {
	return core.Data{"type": "string", "maxLength": limit, "pattern": "\\S"}
}
func enum(values ...string) core.Data { return core.Data{"type": "string", "enum": values} }
func integer(low, high int64) core.Data {
	return core.Data{"type": "integer", "minimum": low, "maximum": high}
}

// Strings, integers and plain records use type-specific constraints, which
// don't apply to null. Keep ID unions explicit so batches can substitute a
// typed reference in the non-null branch without changing nullability.
func nullable(s core.Data) core.Data {
	if typ := s.String("type"); typ != "" && s["format"] != "uuid" && s["enum"] == nil {
		out := maps.Clone(s)
		out["type"] = []string{typ, "null"}
		return out
	}
	return core.Data{"anyOf": []core.Data{s, {"type": "null"}}}
}
func array(items core.Data, low, high int) core.Data {
	schema := core.Data{"type": "array", "items": items, "maxItems": high}
	if low > 0 {
		schema["minItems"] = low
	}
	return schema
}
func unique(items core.Data, low, high int) core.Data {
	s := array(items, low, high)
	s["uniqueItems"] = true
	return s
}
func object(props core.Data, required ...string) core.Data {
	s := core.Data{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func scoped(props core.Data, required ...string) core.Data {
	props["book_id"] = id
	return object(props, append([]string{"book_id"}, required...)...)
}

func paged(props core.Data) core.Data {
	props["cursor"] = core.Data{"type": "string", "pattern": "^[A-Za-z0-9._~-]{1,512}$", "description": "Pass next_cursor from the previous page with the same filters."}
	props["limit"] = core.Data{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}
	return props
}

func patchable(patch bool, props core.Data, required ...string) core.Data {
	if patch {
		s := object(props)
		s["minProperties"] = 1
		return s
	}
	return object(props, required...)
}

func money(patch bool, minimum int64) core.Data {
	s := patchable(patch, core.Data{"amount": integer(minimum, fields.MaxAmount), "currency": currency}, "amount", "currency")
	s["description"] = "Integer amount in the currency's smallest unit."
	return s
}

func timeInput(patch bool) core.Data {
	if patch {
		return patchable(true, core.Data{"kind": enum("exact", "range", "period", "none"), "start": clockTime, "end": clockTime, "label": nonblank(10)})
	}
	return core.Data{"oneOf": []core.Data{
		object(core.Data{"kind": enum("none")}, "kind"),
		object(core.Data{"kind": enum("exact"), "start": clockTime}, "kind", "start"),
		object(core.Data{"kind": enum("range"), "start": clockTime, "end": clockTime}, "kind", "start", "end"),
		object(core.Data{"kind": enum("period"), "label": nonblank(10)}, "kind", "label"),
	}}
}

func transport(patch bool) core.Data {
	return patchable(patch, core.Data{
		"from": nonblank(120), "to": nonblank(120), "service": nonblank(80), "pax": integer(1, 12),
		"number": nullable(text(60)), "depart_time": nullable(clockTime), "arrive_time": nullable(clockTime),
		"seat_class": nullable(text(60)), "fare": nullable(money(patch, 0)), "seats": nullable(text(200)),
		"reservation_no": nullable(nonblank(60)), "pickup": nullable(text(500)),
		"booking_rule": nullable(core.Data{"type": "string", "maxLength": 100, "pattern": "^[a-z0-9_]+(\\.[a-z0-9_]+)*$"}),
	}, "from", "to", "service", "pax")
}

func stay(patch bool) core.Data {
	return patchable(patch, core.Data{
		"check_in_date": date, "check_out_date": date,
		"check_in_time": nullable(clockTime), "check_out_time": nullable(clockTime),
		"room": nullable(text(120)), "guests": nullable(integer(1, 12)), "confirmation_no": nullable(nonblank(60)),
	}, "check_in_date", "check_out_date")
}

func placeFields() core.Data {
	return core.Data{"name": nonblank(120), "address": nullable(text(500)), "maps_url": nullable(httpURL)}
}

func edit(target string, props core.Data, required ...string) core.Data {
	props[target] = id
	props["version"] = version
	return scoped(props, append([]string{target, "version"}, required...)...)
}

// A tax edit must use either the individual fields or the full refund.
func anyField(props core.Data) []core.Data {
	var choices []core.Data
	for _, key := range slices.Sorted(maps.Keys(props)) {
		choices = append(choices, core.Data{"required": []string{key}})
	}
	return choices
}

func update(target string, props core.Data) core.Data {
	s := edit(target, props)
	s["minProperties"] = 4 // book_id, target, version and at least one edit
	return s
}

func candidateFields(patch bool) core.Data {
	link := object(core.Data{"url": httpURL, "label": nonblank(80)}, "url", "label")
	estimate := patchable(patch, core.Data{"min": integer(0, fields.MaxAmount), "max": integer(0, fields.MaxAmount), "currency": currency}, "min", "max", "currency")
	return core.Data{
		"name": nonblank(80), "note": nullable(text(2000)), "links": array(link, 0, 20),
		"place": nullable(patchable(patch, placeFields(), "name")), "estimate": nullable(estimate),
		"estimate_per_person": boolean,
		"transport":           nullable(transport(patch)), "stay": nullable(stay(patch)),
	}
}

func candidatePatch() core.Data {
	props := candidateFields(true)
	props["candidate_id"] = id
	input := edit("item_id", props, "candidate_id")
	input["minProperties"] = 5 // book_id, item_id, candidate_id, version and an edit
	return input
}

func itemInput(patch bool) core.Data {
	props := candidateFields(patch)
	props["title"], props["type"] = props["name"], category
	delete(props, "name")
	props["time"], props["participant_ids"] = timeInput(patch), unique(id, 0, 12)
	props["needs_booking"], props["highlight"] = boolean, boolean
	props["candidates"] = array(object(candidateFields(false), "name"), 2, 6)
	props["decide_by"] = nullable(date)
	if patch {
		props["cover_photo_id"] = nullable(id)
		return update("item_id", props)
	}
	props["date"], props["after"] = date, nullable(id)
	s := scoped(props, "date", "title")
	s["allOf"] = []core.Data{requireType("transport"), requireType("stay")}
	return s
}

func requireType(name string) core.Data {
	return core.Data{
		"if":   core.Data{"required": []string{name}, "properties": core.Data{name: core.Data{"type": "object"}}},
		"then": core.Data{"required": []string{"type"}, "properties": core.Data{"type": enum(name)}},
	}
}

func legInput(endpoint core.Data) core.Data {
	s := scoped(core.Data{
		"date": date, "from_item_id": nullable(endpoint), "to_item_id": nullable(endpoint),
		"leg_id": id, "version": version, "mode": enum(schedule.LegModes()...), "line": nullable(nonblank(100)),
		"minutes": nullable(integer(0, 1440)), "note": nullable(text(500)), "cost": nullable(money(false, 0)),
		"cost_per_person": boolean, "maps_url": nullable(httpURL),
	}, "date", "mode")
	s["anyOf"] = []core.Data{
		{"required": []string{"from_item_id"}, "properties": core.Data{"from_item_id": endpoint}},
		{"required": []string{"to_item_id"}, "properties": core.Data{"to_item_id": endpoint}},
	}
	s["dependentRequired"] = core.Data{"leg_id": []string{"version"}}
	return s
}

func dayInput() core.Data {
	props := core.Data{"city": nullable(text(40)), "title": nullable(nonblank(80)), "photo_id": nullable(id)}
	props["date"], props["version"] = date, initialVersion
	s := scoped(props, "date", "version")
	s["minProperties"] = 4 // book_id, date, version and an edit
	return s
}

// IDs and versions are a pair. Omitting both creates a new entity. Supplying
// both edits one or more fields without replacing omitted values.
func upsert(key string, props core.Data, required ...string) core.Data {
	props[key] = id
	props["version"] = version
	s := scoped(props)
	s["if"] = core.Data{"required": []string{key}}
	s["then"] = core.Data{"required": []string{"version"}, "minProperties": 4}
	s["else"] = core.Data{"required": required, "not": core.Data{"required": []string{"version"}}}
	return s
}

func bookingInput(itemID core.Data) core.Data {
	s := upsert("booking_id", core.Data{
		"title": nonblank(100), "item_id": nullable(itemID), "assignee_member_id": nullable(id),
		"due_date": nullable(date), "status": bookingStatus, "paid": nullable(money(true, 0)),
		"free_cancel_until": nullable(date), "confirmation_no": nullable(nonblank(60)), "note": nullable(text(500)),
	}, "title")
	core.Object(s["else"])["properties"] = core.Data{"paid": nullable(money(false, 0))}
	return s
}

func pageInput() core.Data {
	return upsert("page_id", core.Data{
		"title": nonblank(80), "body_md": markdown, "sort": nonblank(128), "kind": enum("page", "original"), "pinned_date": nullable(date),
	}, "title", "body_md")
}

func taxFields(patch bool) core.Data {
	return core.Data{
		"status": refundStatus, "passport_member_id": id, "store": nonblank(120), "purchase_date": date,
		"tax_rate": enum("0.10", "0.08"), "tax_included": money(patch, 1), "estimated_refund": money(patch, 0),
		"refunded": nullable(money(patch, 0)), "refund_method": nullable(text(200)),
	}
}

func taxInput() core.Data {
	props := taxFields(true)
	flat := anyField(props)
	props["tax_refund"] = nullable(patchable(true, taxFields(true)))
	s := edit("expense_id", props)
	s["oneOf"] = []core.Data{{"required": []string{"tax_refund"}}, {"anyOf": flat}}
	return s
}

func expenseInput(patch bool) core.Data {
	payer := object(core.Data{"member_id": id, "amount": integer(1, fields.MaxAmount)}, "member_id", "amount")
	part := object(core.Data{"member_id": id, "amount": integer(1, fields.MaxAmount), "shares": integer(1, 1000000)}, "member_id")
	split := patchable(patch, core.Data{
		"mode": enum("equal", "subset", "shares", "exact", "personal"), "parts": array(part, 0, 12),
	}, "mode", "parts")
	tax := patchable(patch, taxFields(patch), "status", "passport_member_id", "store", "purchase_date", "tax_rate", "tax_included")
	props := core.Data{
		"date": date, "description": nullable(text(200)), "category": category,
		"amount": money(patch, 1), "charged": nullable(money(patch, 1)), "payers": array(payer, 1, 2),
		"split": split, "item_id": nullable(id), "booking_id": nullable(id), "tax_refund": nullable(tax),
	}
	if patch {
		return update("expense_id", props)
	}
	return scoped(props, "amount")
}

func createBookInput() core.Data {
	// Use explicit space separators in the trim rule, so that JSON Schema
	// clients without Unicode space classes still accept padded names.
	const spaces = " \u00A0\u1680\u2000-\u200A\u202F\u205F\u3000"
	name := core.Data{"type": "string", "pattern": "^[" + spaces + "]*[^" + spaces + "].{0,19}[" + spaces + "]*$",
		// Match OpenAPI's U+E0000..U+E0FFF bounds without an astral-to-astral
		// range, which some JavaScript validators parse as reversed surrogates.
		"not": core.Data{"anyOf": []core.Data{
			{"pattern": "[\\x00-\\x1F\\x7F-\\x9F\u061C\u200B\u200E\u200F\u2028-\u202E\u2066-\u2069]"},
			{"allOf": []core.Data{
				{"pattern": "^([\\p{Zs}\\p{Cf}\u034F\u115F\u1160\u17B4\u17B5\u180B-\u180F\u2065\u3164\uFE00-\uFE0F\uFFA0\uFFF0-\uFFF8]|[^\\x00-\U000DFFFF])+$"},
				{"pattern": "^[\\x00-\U000E0FFF]+$"},
			}},
		}},
		"description": "1–20 Unicode code points after trimming spaces. No controls, line or paragraph separators, U+200B or bidi controls. Include visible text or emoji. Emoji sequences may contain joiners and variation selectors."}
	zone := core.Data{"type": "string", "maxLength": 64, "pattern": "^[A-Za-z][A-Za-z0-9_+.-]*(/[A-Za-z0-9_+.-]+)*$", "description": "IANA time zone."}
	return object(core.Data{
		"title": nonblank(80), "start_date": date, "end_date": date, "timezone": zone,
		"local_currency": currency, "settle_currency": currency, "member_names": unique(name, 0, 11),
	}, "title", "start_date", "end_date", "timezone", "local_currency", "settle_currency")
}

func restoreInput() core.Data {
	field := core.Data{"type": "string", "pattern": "^[a-z][a-z0-9_]{0,127}$"}
	entity := enum("item", "leg", "booking", "expense", "transfer", "rate", "page", "journal", "attachment")
	props := core.Data{"from": id, "field": field, "version": initialVersion}
	byID, byDate := maps.Clone(props), maps.Clone(props)
	byID["entity"], byID["entity_id"] = entity, id
	byDate["entity"], byDate["date"] = enum("day"), date
	record := scoped(byID, "from", "entity", "entity_id", "version")
	record["if"] = core.Data{"properties": core.Data{"entity": enum("attachment")}}
	record["then"] = core.Data{"properties": core.Data{"field": enum("role")}}
	return core.Data{"type": "object", "oneOf": []core.Data{
		record,
		scoped(byDate, "from", "entity", "date", "version"),
		scoped(core.Data{"change_set_id": id}, "change_set_id"),
	}}
}
