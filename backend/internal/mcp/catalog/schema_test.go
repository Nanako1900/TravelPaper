package catalog_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Compile what clients discover independently of the catalog's internal
// validators. Every nested operation must obey its individual tool schema.
func published(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	out := map[string]*jsonschema.Schema{}
	for _, tool := range catalog.Tools(true) {
		uri := "urn:test:" + tool.Name
		if err := compiler.AddResource(uri, core.Clone[any](tool.Input)); err != nil {
			t.Fatal(err)
		}
		check, err := compiler.Compile(uri)
		if err != nil {
			t.Fatal(err)
		}
		out[tool.Name] = check
	}
	return out
}

func TestPublishedSchemasRequireMatchingSingleAndBatchArguments(t *testing.T) {
	f := newTrip()
	check := published(t)
	content := strings.Fields(`add_item update_item move_item remove_item set_place set_leg set_day upsert_booking add_photo
		add_candidate update_candidate remove_candidate choose_candidate
		add_expense update_expense remove_expense set_tax_refund set_rate mark_transfer_sent upsert_page write_journal`)
	for name, args := range f.examples() {
		t.Run(name, func(t *testing.T) {
			validate := func(tool string, params core.Data, valid bool) {
				t.Helper()
				err := check[tool].Validate(core.Clone[any](f.args(tool, params)))
				if (err == nil) != valid {
					t.Fatalf("schema %s, expected valid=%t, got %v", tool, valid, err)
				}
			}
			validate(name, args, true)
			extra := maps.Clone(args)
			extra["via"] = "web"
			validate(name, extra, false)
			allowed := slices.Contains(content, name)
			validate("apply_changes", ops(op(name, args)), allowed)
			validate("apply_changes", ops(op(name, f.args(name, args))), allowed)
			validate("apply_changes", ops(op(name, extra)), false)
			if _, requiresVersion := args["version"]; requiresVersion {
				delete(args, "version")
				validate(name, args, false)
				validate("apply_changes", ops(op(name, args)), false)
			}
		})
	}
}

func TestEmptyEditsAndMalformedNestedDocumentsAreRejected(t *testing.T) {
	f := newTrip()
	for name, args := range map[string]core.Data{
		"update_item":        {"item_id": core.NewID(), "version": 1},
		"update_candidate":   {"item_id": core.NewID(), "candidate_id": core.NewID(), "version": 1},
		"choose_candidate":   {"item_id": core.NewID(), "version": 1},
		"update_expense":     {"expense_id": core.NewID(), "version": 1},
		"upsert_booking":     {"booking_id": core.NewID(), "version": 1},
		"upsert_page":        {"page_id": core.NewID(), "version": 1},
		"set_day":            {"date": first, "version": 0},
		"set_tax_refund":     {"expense_id": core.NewID(), "version": 1},
		"set_leg":            {"date": first, "mode": "walk", "to_item_id": core.NewID(), "leg_id": core.NewID()},
		"add_expense":        {"amount": cost(1), "payers": []core.Data{{"member_id": f.me.MemberID, "amount": json.Number("1e0")}}},
		"add_item":           {"date": first, "title": "雾川", "time": core.Data{"kind": "range", "start": "09:00"}},
		"mark_transfer_sent": {"from_member_id": f.peer.MemberID, "to_member_id": f.me.MemberID, "amount": cost(10)},
	} {
		f.refused(t, f.me, name, args, core.InvalidRequest)
		f.refused(t, f.me, "apply_changes", ops(op(name, args)), core.InvalidRequest)
		f.refused(t, f.me, "apply_changes", ops(op(name, f.args(name, args))), core.InvalidRequest)
	}
}

func TestStrictActorAndOperationBoundaries(t *testing.T) {
	f := newTrip()
	for _, change := range []func(*core.Actor){
		func(a *core.Actor) { a.Connection = nil },
		func(a *core.Actor) { a.AIConnectionID = "" },
		func(a *core.Actor) { a.UserID = "" },
		func(a *core.Actor) { a.Via = core.Share },
	} {
		incomplete := core.Clone(f.me)
		change(&incomplete)
		f.refused(t, incomplete, "get_rules", core.Data{"country": "jp"}, core.Unauthenticated)
	}
	for _, tool := range []string{"createItem", "patchBook", "applyChanges", "uploadAttachment", "getAttachment", "addPhoto", "listInbox", "fileAttachment", "removePhoto"} {
		f.refused(t, f.me, tool, nil, core.InvalidRequest)
	}
	for _, tool := range []string{"attach_file", "get_attachment", "add_photo", "list_inbox", "file_inbox_item", "remove_photo"} {
		if tool != "list_inbox" {
			f.refused(t, f.me, tool, nil, core.InvalidRequest)
		}
		args := f.examples()[tool]
		if tool == "add_photo" {
			// A batch still needs a source, just like a standalone photo.
			delete(args, "data_base64")
			delete(args, "source_url")
		}
		f.refused(t, f.me, "apply_changes", ops(op(tool, args)), core.InvalidRequest)
	}
	var nested any = addItem()
	for range 33 {
		nested = core.Data{"arguments": nested}
	}
	f.refused(t, f.me, "apply_changes", core.Data{"ops": []any{nested}}, core.InvalidRequest)
	f.refused(t, f.me, "apply_changes", ops(), core.InvalidRequest)
	f.refused(t, f.me, "apply_changes", core.Data{"ops": slices.Repeat([]core.Data{op("add_item", addItem())}, 501)}, core.InvalidRequest)
}

func TestNestedItineraryAndLedgerFieldsRoundTrip(t *testing.T) {
	f := newTrip()
	ride := addItem()
	ride["type"] = "transport"
	ride["transport"] = core.Data{"from": "雾川", "to": "星原", "service": "雾川", "pax": 2, "fare": cost(100)}
	ride["estimate"] = core.Data{"currency": "JPY", "min": 100, "max": 200}
	ride["participant_ids"] = []string{f.me.MemberID, f.peer.MemberID}
	ride["time"] = core.Data{"kind": "range", "start": "09:00", "end": "10:00"}
	tripItem := f.ok(t, "add_item", ride, 201)
	patch := core.Data{"item_id": tripItem["id"], "version": 1, "transport": core.Data{"fare": core.Data{"amount": 150}}}
	updated := f.ok(t, "update_item", patch, 200)
	transport := core.Object(updated["transport"])
	number(t, core.Object(transport["fare"]), "amount", 150)
	if transport["from"] != "雾川" || transport["to"] != "星原" {
		t.Fatal(updated)
	}
	stay := addItem()
	stay["type"], stay["stay"] = "stay", core.Data{"check_in_date": first, "check_out_date": second, "guests": 2}
	if entry := f.ok(t, "add_item", stay, 201); core.Object(entry["stay"])["check_out_date"] != second {
		t.Fatal(entry)
	}
	expense := core.Data{"amount": cost(100), "item_id": tripItem["id"], "payers": []core.Data{{"member_id": f.me.MemberID, "amount": 100}},
		"split": core.Data{"mode": "shares", "parts": []core.Data{{"member_id": f.me.MemberID, "shares": 2}, {"member_id": f.peer.MemberID, "shares": 3}}}}
	result := f.ok(t, "add_expense", expense, 201)
	rows(t, core.Object(result["split"]), "parts", 2)
	if result["item_id"] != tripItem["id"] {
		t.Fatal(result)
	}
}

func TestInvalidArgumentsReportDeclaredNamesWithoutEchoingUserData(t *testing.T) {
	f := newTrip()
	for _, tc := range []struct {
		name  string
		args  core.Data
		field string
	}{
		{"list_books", core.Data{"limit": 101}, "limit"},
		{"update_item", core.Data{"item_id": core.NewID(), "title": "星原"}, "version"},
		{"set_leg", core.Data{"leg_id": core.NewID(), "date": first, "mode": "walk", "to_item_id": core.NewID()}, "version"},
		{"add_expense", core.Data{"amount": cost(json.Number("1.00"))}, "amount"},
		{"add_item", core.Data{"date": first, "title": "星原", "雾川": "星原"}, "arguments"},
		{"apply_changes", ops(op("add_item", core.Data{"date": first})), "ops"},
	} {
		err := f.refused(t, f.me, tc.name, tc.args, core.InvalidRequest)
		if !slices.Equal(err.Fields, []string{tc.field}) {
			t.Fatalf("%s fields = %v, want %s", tc.name, err.Fields, tc.field)
		}
	}
}

func TestPublishedBookNamesAllowPaddingButRejectInvisibleControls(t *testing.T) {
	schema := published(t)["create_book"]
	for _, tc := range []struct {
		name  string
		valid bool
	}{
		{"　" + strings.Repeat("树", 20) + "  ", true},
		{"小 禾", true},
		{"小禾❤️", true}, {"团团👩‍🚀", true},
		{"团\u034f团", true}, {"小\U000e0001禾", true},
		{"\ufe0f", false}, {"\u200c\ufe0f\u034f", false}, {"\U000e0001", false}, {"团\u180b团", true}, {"小禾\U000e0100", true},
		{"\u3164", false}, {"团\U000e0fff团", true}, {"团\u0301团", true}, {"小\U000f0000禾", true},
		{"　 ", false},
		{strings.Repeat("树", 21), false},
		{"阿树\t", false},
		{"\n小禾", false},
		{"团\u200b团", false},
		{"\u0085小禾", false}, {"小禾\u2028", false}, {"\u2029小禾", false},
		{"\u061c小禾", false}, {"团\u200e团", false}, {"小禾\u200f", false},
		{"团\u202a团", false}, {"\u202e小禾", false}, {"小禾\u2066", false}, {"小\u2069禾", false},
	} {
		input := bookInput()
		input["member_names"] = []string{tc.name}
		if err := schema.Validate(core.Clone[any](input)); (err == nil) != tc.valid {
			t.Fatalf("create_book name %q expected valid=%v: %v", tc.name, tc.valid, err)
		}
	}
}

// Redundant book_id is allowed in a batch. It must never satisfy the
// "at least one edit" constraint, even inside the edit branch of an upsert.
func TestPublishedEditsRequireAChangeWithOrWithoutAnInheritedBook(t *testing.T) {
	f := newTrip()
	schemas := published(t)
	id := core.NewID()
	for _, tc := range []struct {
		tool string
		keys core.Data
		edit string
	}{
		{"update_item", core.Data{"item_id": id, "version": 1}, "note"},
		{"update_candidate", core.Data{"item_id": id, "candidate_id": core.NewID(), "version": 1}, "note"},
		{"update_expense", core.Data{"expense_id": id, "version": 1}, "description"},
		{"upsert_booking", core.Data{"booking_id": id, "version": 1}, "note"},
		{"upsert_page", core.Data{"page_id": id, "version": 1}, "pinned_date"},
		{"set_day", core.Data{"date": first, "version": 0}, "title"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			check := func(args core.Data, valid bool) {
				t.Helper()
				standalone := f.args(tc.tool, args)
				for _, path := range []struct {
					name  string
					input core.Data
				}{
					{tc.tool, standalone},
					{"apply_changes", f.args("apply_changes", ops(op(tc.tool, args)))},
					{"apply_changes", f.args("apply_changes", ops(op(tc.tool, standalone)))},
				} {
					err := schemas[path.name].Validate(core.Clone[any](path.input))
					if (err == nil) != valid {
						t.Fatalf("%s expected valid=%v, got %v", path.name, valid, err)
					}
				}
			}
			check(tc.keys, false)
			tc.keys[tc.edit] = nil // Explicitly clearing a nullable property is an edit.
			check(tc.keys, true)
			tc.keys[tc.edit] = true
			check(tc.keys, false)
			tc.keys[tc.edit] = ""
			check(tc.keys, false)
		})
	}
}
