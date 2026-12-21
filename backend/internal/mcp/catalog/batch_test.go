package catalog_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
)

func stop(ref string) core.Data {
	add := op("add_item", addItem())
	add["ref"] = ref
	return add
}

func routePhoto(ref string) core.Data {
	photo := photoInput()
	photo["target"] = target("item", ref)
	return photo
}

func connectStops(from, to string) core.Data {
	return core.Data{"date": first, "mode": "walk", "from_item_id": from, "to_item_id": to, "minutes": 20}
}

func TestBatchLocalItemLinksConnectLegBookingAndCreditedPhotoWithoutRewritingText(t *testing.T) {
	f := newTrip()
	a, b := stop("A_1"), stop("B")
	core.Object(b["arguments"])["note"] = "$A_1"
	args := ops(a, b, op("set_leg", connectStops("$A_1", "$B")),
		op("upsert_booking", core.Data{"item_id": "$B", "title": "星原"}),
		op("add_photo", routePhoto("$A_1")))
	before := core.Clone(args)
	result := f.call(t, f.me, "apply_changes", args, 200)
	if !reflect.DeepEqual(before, core.Clone(args)) {
		t.Fatal("rewrote caller arguments")
	}
	data := rows(t, body(result), "results", 5)
	from, to := data[0].String("id"), data[1].String("id")
	if !core.ValidID(from) || !core.ValidID(to) || from == to || data[1]["note"] != "$A_1" || data[2]["from_item_id"] != from || data[2]["to_item_id"] != to || data[3]["item_id"] != to || core.Object(data[4]["target"])["id"] != from {
		t.Fatal("unresolved or incorrectly substituted local reference")
	}
	onlyMetadata(t, data[4], "photo", "book")
	if core.Object(data[4]["photo"]).String("source_url") != photoInput().String("source_url") {
		t.Fatal("lost photo credit")
	}
	day := core.Data{"date": first}
	viewed := body(f.call(t, f.peer, "get_day", day, 200))
	items := rows(t, viewed, "items", 2)
	number(t, data[1], "version", 1)
	number(t, items[1], "version", 2)
	if data[1]["booking_id"] != nil || data[0]["cover_photo_id"] != nil {
		t.Fatal("a step's receipt included the effect of a later operation")
	}
	if items[0]["cover_photo_id"] != data[4]["id"] || items[1]["booking_id"] != data[3]["id"] || rows(t, viewed, "legs", 1)[0]["id"] != data[2]["id"] {
		t.Fatal("member cannot see committed links")
	}
	// The inverse deletes five records, so the ordinary review threshold
	// still applies even though the records were submitted in one request.
	inverse := f.call(t, f.me, "undo_change", core.Data{"change_set_id": result.GroupID}, 202)
	rows(t, f.ok(t, "get_day", day, 200), "items", 2)
	approval, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "confirmChangeSet", Target: inverse.GroupID})
	if err != nil || core.Object(approval.Body)["skipped"] != nil || f.Image.Groups[result.GroupID].Status != "reverted" {
		t.Fatal("incomplete reversal of the linked batch", err)
	}
	rows(t, f.ok(t, "get_day", day, 200), "items", 0)
	rows(t, f.ok(t, "list_bookings", nil, 200), "items", 0)
	f.refused(t, f.peer, "get_attachment", core.Data{"attachment_id": data[4]["id"]}, core.NotFound)
}

func TestBatchRefScopeAndPlaceholderSyntaxRejectBeforeWriting(t *testing.T) {
	f := newTrip()
	leg := op("set_leg", connectStops("$a", "$b"))
	wrong := op("set_day", core.Data{"date": first, "city": "雾川", "version": 0})
	wrong["ref"] = "a"
	for name, batch := range map[string]core.Data{
		"duplicate": ops(stop("a"), stop("a")), "forward": ops(stop("a"), leg, stop("b")),
		"unknown": ops(stop("b"), leg), "other tool": ops(wrong), "leading digit": ops(stop("1a")),
		"empty": ops(stop("")), "too long": ops(stop(strings.Repeat("a", 33))), "punctuation": ops(stop("a.b")),
		"nested placeholder":      ops(op("add_item", core.Data{"ref": "a", "date": first, "title": "星原"})),
		"client ID":               ops(op("add_item", core.Data{"id": core.NewID(), "date": first, "title": "星原"})),
		"placeholder as book":     ops(stop("a"), op("set_leg", core.Data{"book_id": "$a", "to_item_id": "$a", "date": first, "mode": "walk"})),
		"unknown booking":         ops(op("upsert_booking", core.Data{"title": "星原", "item_id": "$a"})),
		"unknown photo":           ops(op("add_photo", routePhoto("$a"))),
		"unsupported placeholder": ops(stop("a"), op("remove_expense", core.Data{"expense_id": "$a", "version": 1})),
		"empty endpoint":          ops(stop("a"), op("set_leg", connectStops("$a", "$"))),
	} {
		t.Run(name, func(t *testing.T) {
			bad := f.refused(t, f.me, "apply_changes", batch, core.InvalidRequest)
			field := "ops"
			switch name {
			case "duplicate", "forward", "unknown":
				field = "ops[1]"
			case "unknown booking", "unknown photo":
				field = "ops[0]"
			}
			if !slices.Equal(bad.Fields, []string{field}) {
				t.Fatalf("got fields %v, want %s", bad.Fields, field)
			}
		})
	}
	if len(f.Image.Groups) != 0 {
		t.Fatal("invalid batch committed")
	}
	f.ok(t, "apply_changes", ops(stop("a")), 200)
	f.refused(t, f.me, "apply_changes", ops(op("add_photo", routePhoto("$a"))), core.InvalidRequest)
	f.refused(t, f.me, "set_leg", connectStops("$a", "$b"), core.InvalidRequest)
	f.refused(t, f.me, "upsert_booking", core.Data{"title": "星原", "item_id": "$a"}, core.InvalidRequest)
	f.refused(t, f.me, "add_photo", routePhoto("$a"), core.InvalidRequest)
}

func TestBatchPhotoSchemaRestrictsTargetCountFetchAndOrigin(t *testing.T) {
	f := newTrip()
	check := published(t)["apply_changes"]
	remote := photoInput()
	delete(remote, "data_base64")
	book := photoInput()
	book["target"] = target("book", "$a")
	day := photoInput()
	day["target"] = target("day", "$a")
	photo := op("add_photo", photoInput())
	checkCount := func(n int) core.Data { return ops(slices.Repeat([]core.Data{photo}, n)...) }
	if err := check.Validate(core.Clone[any](f.args("apply_changes", checkCount(16)))); err != nil {
		t.Fatal(err)
	}
	if err := check.Validate(core.Clone[any](f.args("apply_changes", ops(op("add_photo", remote))))); err != nil {
		t.Fatal(err)
	}
	delete(remote, "source_url")
	for _, batch := range []core.Data{ops(op("add_photo", remote)), ops(stop("a"), op("add_photo", book)), ops(stop("a"), op("add_photo", day)), checkCount(17)} {
		if check.Validate(core.Clone[any](f.args("apply_changes", batch))) == nil {
			t.Fatal("schema accepted invalid photo")
		}
		f.refused(t, f.me, "apply_changes", batch, core.InvalidRequest)
	}
	sight := stop("visit")
	core.Object(sight["arguments"])["type"] = "sight"
	art := routePhoto("$visit")
	art["origin"] = "ai_generated"
	problem := f.refused(t, f.me, "apply_changes", ops(sight, photo, op("add_photo", art)), core.RuleViolation)
	if problem.Rule != "photo_origin_restricted" || len(f.Image.Groups) != 0 {
		t.Fatal("AI photo attached to sight or batch partly committed")
	}
	f.files = nil
	f.refused(t, f.me, "apply_changes", ops(photo), core.Internal)
}

func TestHeldBatchDoesNotExposeLocalItemOrPhotoIDsBeforeApproval(t *testing.T) {
	f := newTrip()
	f.me.Connection.HoldChanges = true
	firstDay := core.Data{"date": first}
	read := func() core.Data { return body(f.call(t, f.peer, "check_book", firstDay, 200)) }
	original := read()
	a := stop("a")
	core.Object(a["arguments"])["highlight"] = true
	result := f.call(t, f.me, "apply_changes", ops(a, stop("b"), op("set_leg", connectStops("$a", "$b")), op("add_photo", routePhoto("$a"))), 202)
	if b := body(result); len(b) != 2 || b["status"] != "held" || b["change_set_id"] != result.GroupID || !reflect.DeepEqual(original, read()) {
		t.Fatal("check included held or provisional data")
	}
	approved, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "confirmChangeSet", Target: result.GroupID})
	if err != nil || core.Object(approved.Body)["skipped"] != nil {
		t.Fatal("approval failed", err)
	}
	report := rows(t, read(), "days", 1)[0]
	for _, issue := range rows(t, report, "issues", 7) {
		if !slices.Contains([]string{"missing_day_city", "missing_day_title", "missing_day_photo", "missing_time", "missing_address"}, issue.String("code")) {
			t.Fatal("should have the leg and item photo")
		}
	}
}

func TestReorderDayToolRefusesBatchAndAcceptsEmptyDayWithoutCreatingGroup(t *testing.T) {
	f := newTrip()
	input := core.Data{"date": first, "items": []any{}}
	f.refused(t, f.me, "apply_changes", ops(op("reorder_day", input)), core.InvalidRequest)
	result, err := catalog.Call(t.Context(), f.Engine, f.files, f.me, "reorder_day", f.args("reorder_day", input))
	if err != nil || result.Status != 200 || result.GroupID != "" || len(f.Image.Groups) != 0 || !reflect.DeepEqual(body(result.Result), input) {
		t.Fatal("empty day did not stay empty", err)
	}
}
