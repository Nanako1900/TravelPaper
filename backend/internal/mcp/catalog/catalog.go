package catalog

import (
	"maps"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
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

func (c catalog) read(name, description string, input core.Data) {
	c[name] = entry{Tool: Tool{Name: name, Description: description, Input: input, ReadOnly: true}}
}

func (c catalog) write(name, command, target, description string, input core.Data, destructive bool) {
	c[name] = entry{Tool: Tool{Name: name, Description: description, Input: input, Destructive: destructive}, command: command, target: target, batch: true}
}

func (c catalog) single(name, command, target, description string, input core.Data, destructive bool) {
	c[name] = entry{Tool: Tool{Name: name, Description: description, Input: input, Destructive: destructive}, command: command, target: target}
}

func (c catalog) reads() {
	c.read("list_books", "List accessible books, most recently updated first.", object(paged(core.Data{})))
	c.read("get_book", "Read the book, its members, day summaries and agreed version.", scoped(core.Data{}))
	c.read("get_day", "Read a local day's timeline, routes, checks and journals.", scoped(core.Data{"date": date}, "date"))
	c.read("list_bookings", "List bookings by deadline, optionally filtered by status.", scoped(paged(core.Data{"status": bookingStatus})))
	c.read("list_expenses", "List visible expenses, newest first. A member filter matches payers and participants.", scoped(paged(core.Data{
		"date": date, "category": category, "member_id": id, "item_id": id,
		"tax_refund": enum("any", "pending_customs", "customs_confirmed", "refunded", "failed"),
	})))
	c.read("get_balances", "Read balances, suggested payer, transfers and agreed exchange rates with versions.", scoped(core.Data{}))
	c.read("list_tax_refunds", "Page through tax refund expenses by passport member, with overall totals in local currency.", scoped(paged(core.Data{})))
	c.read("list_pages", "List page titles and versions in reading order. Use get_page for the text.", scoped(paged(core.Data{})))
	c.read("get_page", "Read a page including its Markdown text.", scoped(core.Data{"page_id": id}, "page_id"))
	activity := scoped(paged(core.Data{"change_set_id": id, "status": enum("applied", "held", "discarded", "reverted", "partially_reverted")}))
	activity["if"] = core.Data{"required": []string{"change_set_id"}}
	activity["then"] = core.Data{"maxProperties": 2}
	c.read("get_activity", "List visible change sets, or supply only book_id and change_set_id for a complete change set.", activity)
	c.read("search", "Search visible book text. Returns the first matching excerpt from each record.", scoped(paged(core.Data{"query": nonblank(200)}), "query"))
	c.read("get_rules", "Read dated country rules. Only jp is available.", object(core.Data{"country": core.Data{"type": "string", "pattern": "^[a-z]{2}$"}}, "country"))
	c.read("list_snapshots", "List visible versions of the book, newest first.", scoped(paged(core.Data{})))
	c.read("compare_versions", "Compare a snapshot with another snapshot or the current book. Optionally include only AI changes.", scoped(core.Data{
		"from": id, "to": core.Data{"anyOf": []core.Data{id, enum("now")}, "default": "now"}, "via_ai_only": boolean,
	}, "from"))
}

func (c catalog) content() {
	c.write("add_item", "createItem", "", "Add one itinerary item. For a complete itinerary use apply_changes.", itemInput(false), false)
	c.write("update_item", "patchItem", "item_id", "Edit the supplied item fields at the current version. Set cover_photo_id to one of this item's photo_ids or null for the first photo. Use move_item to change its position.", itemInput(true), true)
	c.write("move_item", "moveItem", "item_id", "Move an item to a date after another item. Omit after_item_id to place it first.", edit("item_id", core.Data{"date": date, "after_item_id": nullable(id)}, "date"), true)
	c.write("remove_item", "deleteItem", "item_id", "Move an item to the trash.", edit("item_id", core.Data{}), true)
	c.write("set_place", "patchItem", "item_id", "Set the item's place and optional address or map link.", edit("item_id", placeFields(), "name"), true)
	c.write("set_leg", "upsertLeg", "", "Connect adjacent items. A missing or null endpoint represents the overnight stay. Include the version when updating.", legInput(), true)
	c.write("set_day", "patchDay", "date", "Edit a day's city, title or primary photo. Set photo_id to one of this day's photo_ids or null for the first photo. Use version zero for an unedited day.", dayInput(), true)
	c.write("upsert_booking", "createBooking", "booking_id", "Create a booking with a title or edit one by booking_id and version. Use status booked to record a reservation.", bookingInput(), true)
	c.write("add_expense", "createExpense", "", "Add an expense in integer minor units. Defaults to today, paid by you and shared equally.", expenseInput(false), false)
	c.write("update_expense", "patchExpense", "expense_id", "Edit supplied expense fields at the current version. Amounts use integer minor units.", expenseInput(true), true)
	c.write("remove_expense", "deleteExpense", "expense_id", "Move an expense to the trash.", edit("expense_id", core.Data{}), true)
	c.write("set_tax_refund", "patchExpense", "expense_id", "Set refund fields on an expense, directly or in tax_refund. Pass tax_refund as null to clear it.", taxInput(), true)
	rate := core.Data{"type": "string", "pattern": "^(0|[1-9][0-9]{0,11})(\\.[0-9]{1,12})?$", "not": core.Data{"pattern": "^0(\\.0+)?$"}}
	c.write("set_rate", "setRate", "currency", "Set the settlement value of one foreign unit as a decimal string. Include version when updating.", scoped(core.Data{"currency": currency, "rate": rate, "version": version}, "currency", "rate"), true)
	c.write("mark_transfer_sent", "markTransferSent", "", "Mark your own payment as sent to a current, claimed member in settlement currency. One-step payments and receipt confirmation require a human.", scoped(core.Data{"to_member_id": id, "amount": money(false, 1)}, "to_member_id", "amount"), false)
	c.write("upsert_page", "createPage", "page_id", "Create a page with title and body_md, or edit one by page_id and version.", pageInput(), true)
	c.write("write_journal", "writeJournal", "date", "Write your own entry for the day. Include version from get_day when editing.", scoped(core.Data{"date": date, "body_md": markdown, "version": initialVersion}, "date", "body_md"), true)
}

func (c catalog) controls() {
	c.single("create_book", "createBook", "", "Open a book on behalf of the connected account. Optional member names are unclaimed.", createBookInput(), false)
	c.single("describe_change", "describeChange", "", "Summarize and close this connection's current change set.", scoped(core.Data{"summary": nonblank(500)}, "summary"), false)
	c.single("undo_change", "undoChange", "change_set_id", "Undo this connection's own change set, or just the listed operations. Later edits are skipped.", scoped(core.Data{"change_set_id": id, "op_ids": unique(id, 1, 10000)}, "change_set_id"), true)
	c.single("create_snapshot", "createSnapshot", "", "Save a named, immutable snapshot.", scoped(core.Data{"name": nonblank(80)}, "name"), false)
	c.single("restore_change", "restoreDifference", "", "Restore a comparison entry using from, entity, its ID or date, and version. Use version zero for deleted records. Specify field for one field. Attachments always restore as a whole. To restore a group use only book_id and change_set_id.", restoreInput(), true)
	c.single("apply_changes", "", "", "Use this for an entire itinerary or many edits. Submit all operations for one book atomically. Any invalid operation rejects the batch. If review is required the entire batch is held.", scoped(core.Data{
		"ops": array(c.operation(), 1, 500), "summary": nonblank(500),
	}, "ops"), true)
}

// Use the very same schemas for individual edits and nested arguments. A
// batch only relaxes the book_id requirement, never the version requirement.
func (c catalog) operation() core.Data {
	var names []string
	for name, item := range c {
		if item.batch {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	op := object(core.Data{
		"tool":      enum(names...),
		"arguments": core.Data{"type": "object", "description": "Use the selected tool's input schema. Omit book_id or repeat the enclosing book_id."},
	}, "tool", "arguments")
	var rules []core.Data
	for _, name := range names {
		input := maps.Clone(c[name].Input)
		required, _ := input["required"].([]string)
		input["required"] = slices.DeleteFunc(slices.Clone(required), func(key string) bool { return key == "book_id" })
		rules = append(rules, core.Data{
			"if":   core.Data{"properties": core.Data{"tool": core.Data{"const": name}}},
			"then": core.Data{"properties": core.Data{"arguments": input}},
		})
	}
	op["allOf"] = rules
	return op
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
