package catalog

import (
	"maps"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/guidance"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Only a registered entry can produce a command name. Tool arguments cannot
// select engine commands, actors, policies or change groups.
type entry struct {
	Tool
	command, target string
	batch           bool
	validator       *jsonschema.Schema
}

type catalog map[string]entry

func (c catalog) read(name string, input core.Data) {
	c[name] = entry{Tool: Tool{Name: name, Input: input, ReadOnly: true}}
}

func (c catalog) write(name, command, target string, input core.Data, destructive bool) {
	c[name] = entry{Tool: Tool{Name: name, Input: input, Destructive: destructive}, command: command, target: target, batch: true}
}

func (c catalog) single(name, command, target string, input core.Data, destructive bool) {
	c[name] = entry{Tool: Tool{Name: name, Input: input, Destructive: destructive}, command: command, target: target}
}

func (c catalog) reads() {
	c.read("list_books", object(paged(core.Data{})))
	c.read("get_book", scoped(core.Data{}))
	c.read("check_book", scoped(core.Data{"date": date}))
	c.read("get_day", scoped(core.Data{"date": date}, "date"))
	c.read("list_bookings", scoped(paged(core.Data{"status": bookingStatus})))
	c.read("list_expenses", scoped(paged(core.Data{
		"date": date, "category": category, "member_id": id, "item_id": id,
		"tax_refund": enum("any", "pending_customs", "customs_confirmed", "refunded", "failed"),
	})))
	c.read("get_balances", scoped(core.Data{}))
	c.read("list_tax_refunds", scoped(paged(core.Data{})))
	c.read("list_pages", scoped(paged(core.Data{})))
	c.read("get_page", scoped(core.Data{"page_id": id}, "page_id"))
	activity := scoped(paged(core.Data{"change_set_id": id, "status": enum("applied", "held", "discarded", "reverted", "partially_reverted")}))
	activity["if"] = core.Data{"required": []string{"change_set_id"}}
	activity["then"] = core.Data{"maxProperties": 2}
	c.read("get_activity", activity)
	c.read("search", scoped(paged(core.Data{"query": nonblank(200)}), "query"))
	c.read("get_rules", object(core.Data{"country": core.Data{"type": "string", "pattern": "^[a-z]{2}$"}}, "country"))
	c.read("list_snapshots", scoped(paged(core.Data{})))
	c.read("compare_versions", scoped(core.Data{
		"from": id, "to": core.Data{"anyOf": []core.Data{id, enum("now")}, "default": "now"}, "via_ai_only": boolean,
	}, "from"))
}

func (c catalog) content() {
	c.write("add_item", "createItem", "", itemInput(false), false)
	c.write("update_item", "patchItem", "item_id", itemInput(true), true)
	c.write("add_candidate", "addCandidate", "item_id", edit("item_id", candidateFields(false), "name"), false)
	c.write("update_candidate", "patchCandidate", "item_id", candidatePatch(), true)
	c.write("remove_candidate", "removeCandidate", "item_id", edit("item_id", core.Data{"candidate_id": id}, "candidate_id"), true)
	c.write("choose_candidate", "chooseCandidate", "item_id", edit("item_id", core.Data{"candidate_id": nullable(id)}, "candidate_id"), true)
	c.write("move_item", "moveItem", "item_id", edit("item_id", core.Data{"date": date, "after_item_id": nullable(id)}, "date"), true)
	c.write("remove_item", "deleteItem", "item_id", edit("item_id", core.Data{}), true)
	c.write("set_place", "patchItem", "item_id", edit("item_id", placeFields(), "name"), true)
	c.write("set_leg", "upsertLeg", "", legInput(id), true)
	c.write("set_day", "patchDay", "date", dayInput(), true)
	c.write("upsert_booking", "createBooking", "booking_id", bookingInput(id), true)
	c.write("add_expense", "createExpense", "", expenseInput(false), false)
	c.write("update_expense", "patchExpense", "expense_id", expenseInput(true), true)
	c.write("remove_expense", "deleteExpense", "expense_id", edit("expense_id", core.Data{}), true)
	c.write("set_tax_refund", "patchExpense", "expense_id", taxInput(), true)
	rate := core.Data{"type": "string", "pattern": "^(0|[1-9][0-9]{0,11})(\\.[0-9]{1,12})?$", "not": core.Data{"pattern": "^0(\\.0+)?$"}}
	c.write("set_rate", "setRate", "currency", scoped(core.Data{"currency": currency, "rate": rate, "version": version}, "currency", "rate"), true)
	c.write("mark_transfer_sent", "markTransferSent", "", scoped(core.Data{"to_member_id": id, "amount": money(false, 1)}, "to_member_id", "amount"), false)
	c.write("upsert_page", "createPage", "page_id", pageInput(), true)
	c.write("write_journal", "writeJournal", "date", scoped(core.Data{"date": date, "body_md": markdown, "version": initialVersion}, "date", "body_md"), true)
}

func (c catalog) controls() {
	position := object(core.Data{"item_id": id, "version": version}, "item_id", "version")
	route := object(core.Data{"leg_id": id, "version": version}, "leg_id", "version")
	c.single("reorder_day", "reorderDay", "date", scoped(core.Data{
		"date": date, "items": array(position, 0, schedule.MaxItems), "legs": array(route, 0, schedule.MaxItems+1),
	}, "date", "items"), true)
	c.single("create_book", "createBook", "", createBookInput(), false)
	c.single("describe_change", "describeChange", "", scoped(core.Data{"summary": nonblank(500)}, "summary"), false)
	c.single("undo_change", "undoChange", "change_set_id", scoped(core.Data{"change_set_id": id, "op_ids": unique(id, 1, 10000)}, "change_set_id"), true)
	c.single("create_snapshot", "createSnapshot", "", scoped(core.Data{"name": nonblank(80)}, "name"), false)
	c.single("restore_change", "restoreDifference", "", restoreInput(), true)
	c.single("apply_changes", "", "", scoped(core.Data{
		"ops": c.operations(), "summary": nonblank(500),
	}, "ops"), true)
}

func newCatalog() catalog {
	c := catalog{}
	c.reads()
	c.content()
	c.attachments()
	c.album()
	c.controls()
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	for name, item := range c {
		item.Description, item.Input = guidance.Describe(name, item.Input)
		compact(item.Input)
		resource := "urn:travelpaper:tool:" + name
		if err := compiler.AddResource(resource, core.Clone[any](item.Input)); err != nil {
			panic(err)
		}
		item.validator = compiler.MustCompile(resource)
		c[name] = item
	}
	return c
}

var registry = newCatalog()

// Tools returns detached descriptions in stable order. The connection must
// explicitly allow opening new books to discover create_book.
func Tools(canCreate bool) []Tool {
	out := make([]Tool, 0, len(registry))
	for _, name := range slices.Sorted(maps.Keys(registry)) {
		if name != "create_book" || canCreate {
			out = append(out, registry[name].Tool)
		}
	}
	return core.Clone(out)
}

// HumanOnly recognizes the names of operations reserved for the website,
// including the web operation IDs. They are never registered as tools.
func HumanOnly(name string) bool {
	switch strings.ToLower(strings.ReplaceAll(name, "_", "")) {
	case "confirmtransfer", "confirmtransferreceived", "marktransferreceived", "confirmreceipt", "confirmreceived", "canceltransfer",
		"setfinal", "setfinalsnapshot", "setsnapshotfinal", "setbaseline", "restoresnapshot", "restoreversion", "restorebook",
		"invite", "invitemember", "createinvite", "getinvite", "setinvite", "acceptinvite", "closeinvite", "rotateinvite", "revokeinvite", "getinvitecover",
		"createinvitelink", "closeinvitelink", "revokeinvitelink",
		"getshare", "setshare", "createshare", "revokeshare", "createsharelink", "revokesharelink", "setsharelink", "getsharelink", "closesharelink", "deletesharelink",
		"createmember", "addmember", "removemember", "requestmemberremoval", "approvememberremoval", "cancelmemberremoval", "unclaimmember", "leavebook",
		"deletebook", "requestbookdeletion", "approvebookdeletion", "cancelbookdeletion",
		"connectai", "disconnectai", "manageaiconnection", "manageaiconnections", "listaiconnections", "createaiconnection", "patchaiconnection", "updateaiconnection", "deleteaiconnection", "revokeaiconnection",
		"disconnectaiconnection", "confirmchangeset", "discardchangeset", "confirmchange", "discardchange", "approvechange", "confirmheldchange", "confirmheldchanges", "applyheldchanges":
		return true
	}
	return false
}
