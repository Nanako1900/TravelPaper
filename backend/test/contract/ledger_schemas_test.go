package contract_test

import (
	"encoding/csv"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

const (
	ledgerMember = "0195f000-0000-7000-8000-000000000101"
	ledgerOther  = "0195f000-0000-7000-8000-000000000102"
)

func ledgerResponse(t *testing.T, d document, path, method, status string) object {
	t.Helper()
	responses := obj(t, operation(t, d, path, method)["responses"])
	response, _ := d.resolve(t, obj(t, responses[status]), "")
	return response
}

func TestLedgerOperationModels(t *testing.T) {
	d := load(t)
	for _, tc := range []struct{ path, verb, input, status, output string }{
		{"/expenses", "get", "", "200", "ExpenseList"},
		{"/expenses", "post", "NewExpense", "201", "Expense"},
		{"/expenses/{expense_id}", "get", "", "200", "Expense"},
		{"/expenses/{expense_id}", "patch", "ExpensePatch", "200", "Expense"},
		{"/expenses/{expense_id}", "delete", "", "204", ""},
		{"/balances", "get", "", "200", "BalanceSummary"},
		{"/settlement", "get", "", "200", "Settlement"},
		{"/transfers", "post", "NewTransfer", "201", "StoredTransfer"},
		{"/transfers/received", "post", "NewTransfer", "201", "StoredTransfer"},
		{"/transfers/received", "post", "NewTransfer", "200", "StoredTransfer"},
		{"/transfers/{transfer_id}/confirm", "post", "EmptyAction", "200", "StoredTransfer"},
		{"/transfers/{transfer_id}", "delete", "", "204", ""},
		{"/rates", "get", "", "200", "RateTable"},
		{"/rates/{currency}", "put", "SetRateBody", "201", "Rate"},
		{"/rates/{currency}", "put", "SetRateBody", "200", "Rate"},
		{"/budget", "get", "", "200", "Budget"},
		{"/tax-refunds", "get", "", "200", "TaxRefundOverview"},
	} {
		t.Run(tc.verb+tc.path+"/"+tc.status, func(t *testing.T) {
			op := operation(t, d, tc.path, tc.verb)
			checkLedgerAccess(t, d, op, tc.verb)
			if tc.input != "" {
				body := obj(t, op["requestBody"])
				if body["required"] != (tc.input != "EmptyAction") {
					t.Errorf("wrong request body policy for %s", tc.input)
				}
				checkLedgerMedia(t, mediaType(t, body), tc.input)
				if tc.verb == "patch" {
					checkLedgerMedia(t, obj(t, obj(t, body["content"])["application/merge-patch+json"]), tc.input)
				}
			} else if op["requestBody"] != nil {
				t.Error("unexpected request body")
			}
			response := ledgerResponse(t, d, tc.path, tc.verb, tc.status)
			if tc.output != "" {
				checkLedgerMedia(t, mediaType(t, response), tc.output)
			} else if response["content"] != nil {
				t.Error("a 204 response must have no body")
			}
		})
	}
}

func checkLedgerMedia(t *testing.T, media object, model string) {
	t.Helper()
	if got := obj(t, media["schema"])["$ref"]; got != schemas+model {
		t.Errorf("schema = %v, want %s", got, model)
	}
}

func checkLedgerAccess(t *testing.T, d document, op object, method string) {
	t.Helper()
	human := op["operationId"] == "recordTransferReceived" || op["operationId"] == "confirmTransfer" || op["operationId"] == "cancelTransfer"
	security, _ := op["security"].([]any)
	var session, app, bearer bool
	for _, raw := range security {
		auth := obj(t, raw)
		switch {
		case len(auth) == 1 && auth["AppSession"] != nil:
			app = true
		case len(auth) == 1 && auth["Bearer"] != nil:
			bearer = true
		case method == "get" && len(auth) == 1 && auth["Session"] != nil:
			session = true
		case method != "get" && len(auth) == 2 && auth["Session"] != nil && auth["Csrf"] != nil:
			session = true
		default:
			t.Fatalf("unexpected ledger authentication alternative: %v", auth)
		}
	}
	if !session || !app || bearer == human {
		t.Errorf("session=%v app=%v bearer=%v, expected browser, app and bearer=%v", session, app, bearer, !human)
	}
	responses := obj(t, op["responses"])
	for _, status := range []string{"401", "403", "404"} {
		if responses[status] == nil {
			t.Errorf("missing HTTP %s", status)
		}
	}
	if human || op["operationId"] == "markTransferSent" {
		forbidden, _ := d.resolve(t, obj(t, responses["403"]), "")
		forbiddenCodes := map[string]string{}
		d.checkErrors(t, "403", mediaType(t, forbidden), forbiddenCodes)
		for _, code := range []string{"forbidden", "human_only"} {
			if _, ok := forbiddenCodes[code]; !ok {
				t.Errorf("missing web-only error %s", code)
			}
		}
	}
}

func TestLedgerExpenseFilters(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/expenses", "get")
	parameters, _ := op["parameters"].([]any)
	paths := map[string]string{}
	for _, raw := range parameters {
		param, ref := d.resolve(t, obj(t, raw), "")
		name, _ := param["name"].(string)
		if param["in"] != "query" || param["required"] != false || paths[name] != "" {
			t.Fatalf("unexpected query parameter %s", name)
		}
		paths[name] = ref + "/schema"
		if name == "limit" && obj(t, param["schema"])["default"] != 20.0 {
			t.Error("expense pages must default to 20 entries")
		}
	}
	for _, tc := range []struct {
		field, keyword string
		good, bad      any
	}{
		{"date", "format", "2028-02-29", "2027-02-29"},
		{"category", "enum", "shop", "shopping"},
		{"member_id", "pattern", ledgerMember, "0195f000-0000-4000-8000-000000000101"},
		{"item_id", "pattern", ledgerOther, "0195f000-0000-4000-8000-000000000102"},
		{"tax_refund", "enum", "any", "none"},
		{"cursor", "pattern", "next-page", "next page"},
		{"limit", "minimum", 1, 0},
		{"limit", "maximum", 100, 101},
	} {
		path := paths[tc.field]
		if path == "" {
			t.Fatalf("missing filter %s", tc.field)
		}
		d.check(t, path, tc.good)
		d.reject(t, path, tc.bad, "", tc.keyword)
	}
	for _, status := range []string{"pending_customs", "customs_confirmed", "refunded", "failed"} {
		d.check(t, paths["tax_refund"], status)
	}
}

func TestLedgerExpenseWriteFields(t *testing.T) {
	d := load(t)
	const create = schemas + "NewExpense"
	const patch = schemas + "ExpensePatch"
	amount := object{"amount": 3300, "currency": "JPY"}
	minimal := object{"amount": amount}
	d.check(t, create, minimal)
	d.reject(t, create, object{}, "", "required")
	for _, field := range []string{"amount", "currency"} {
		partial := maps.Clone(amount)
		delete(partial, field)
		d.reject(t, create, object{"amount": partial}, "/amount", "required")
	}
	for _, path := range []string{create, patch} {
		d.check(t, path, minimal)
		for field, value := range map[string]any{"effective": amount, "attachment_ids": []any{}, "version": 1, "id": ledgerMember} {
			input := maps.Clone(minimal)
			input[field] = value
			d.reject(t, path, input, "", "additionalProperties")
		}
		for _, field := range []string{"date", "category", "amount", "payers", "split"} {
			input := maps.Clone(minimal)
			input[field] = nil
			d.reject(t, path, input, "/"+field, "type")
		}
		for _, field := range []string{"description", "charged", "item_id", "booking_id", "tax_refund"} {
			input := maps.Clone(minimal)
			input[field] = nil
			d.check(t, path, input)
		}
	}
	amount["amount"] = json.Number("3300.5")
	d.reject(t, create, minimal, "/amount/amount", "type")
	for _, path := range []string{create, patch} {
		amount["amount"] = 1
		d.check(t, path, minimal)
		amount["amount"] = 0
		d.reject(t, path, minimal, "/amount/amount", "minimum")
		amount["amount"] = 9007199254740991
		d.check(t, path, minimal)
		amount["amount"] = 9007199254740992
		d.reject(t, path, minimal, "/amount/amount", "maximum")
	}
}

func TestLedgerExpensePayerBoundsAndSplits(t *testing.T) {
	d := load(t)
	const model = schemas + "NewExpense"
	a := object{"member_id": ledgerMember, "amount": 2000}
	b := object{"member_id": ledgerOther, "amount": 1300}
	input := object{"amount": object{"amount": 3300, "currency": "JPY"}, "payers": []any{a, b}}
	d.check(t, model, input)
	a["amount"] = json.Number("2000.5")
	d.reject(t, model, input, "/payers/0/amount", "type")
	a["amount"] = 2000
	input["payers"] = []any{}
	d.reject(t, model, input, "/payers", "minItems")
	input["payers"] = []any{a, object{"member_id": ledgerOther, "amount": 1200},
		object{"member_id": "0195f000-0000-7000-8000-000000000103", "amount": 100}}
	d.reject(t, model, input, "/payers", "maxItems")
	delete(input, "payers")
	for mode, parts := range map[string][]any{
		"equal":    {object{"member_id": ledgerMember}, object{"member_id": ledgerOther}},
		"subset":   {object{"member_id": ledgerMember}},
		"personal": {object{"member_id": ledgerMember}},
		"shares":   {object{"member_id": ledgerMember, "shares": 2}, object{"member_id": ledgerOther, "shares": 1}},
		"exact":    {a, b},
	} {
		split := object{"mode": mode, "parts": parts}
		input["split"] = split
		d.check(t, model, input)
		split["mode"] = "unsupported"
		d.reject(t, model, input, "/split/mode", "enum")
	}
}

func TestLedgerCSVIsAnAttachmentWithStableColumns(t *testing.T) {
	d := load(t)
	checkLedgerAccess(t, d, operation(t, d, "/expenses.csv", "get"), "get")
	response := ledgerResponse(t, d, "/expenses.csv", "get", "200")
	const base = "#/paths/~1api~1v1~1books~1{book_id}~1expenses.csv/get/responses/200"
	raw := obj(t, obj(t, response["headers"])["Content-Disposition"])
	disposition, ref := d.resolve(t, raw, base+"/headers/Content-Disposition")
	const attachment = `attachment; filename="expenses.csv"`
	if disposition["required"] != true || disposition["example"] != attachment {
		t.Fatalf("unexpected download header: %v", disposition)
	}
	d.check(t, ref+"/schema", attachment)
	d.reject(t, ref+"/schema", `inline; filename="expenses.csv"`, "", "const")
	media := obj(t, obj(t, response["content"])["text/csv"])
	if obj(t, media["schema"])["type"] != "string" {
		t.Fatal("expected a text response")
	}
	sample, ok := d.exampleValue(t, obj(t, media["examples"])["default"]).(string)
	if !ok || !utf8.ValidString(sample) || !strings.HasPrefix(sample, "\ufeff") {
		t.Fatal("expected a UTF-8 CSV sample")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(sample, "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	columns := strings.Fields("id date description category amount currency charged_amount charged_currency effective_amount settle_currency split_mode tax_refund_status payers participants")
	if len(rows) < 2 || !slices.Equal(rows[0], columns) || rows[1][4] != "13200" || rows[1][8] != "660.00" || rows[1][12] != "阿树" || rows[1][13] != "阿树、小禾" {
		t.Fatalf("expected header and a complete data row, got %v", rows)
	}
}

func TestLedgerExpensePatchAllowsPartialObjectsAndRequiresCompletePayers(t *testing.T) {
	d := load(t)
	const path = schemas + "ExpensePatch"
	d.reject(t, path, object{}, "", "minProperties")
	for field, fragment := range map[string]object{
		"amount": {"amount": 2400}, "charged": {"currency": "CNY"},
		"split":      {"parts": []any{object{"member_id": ledgerMember}}},
		"tax_refund": {"status": "customs_confirmed"},
	} {
		d.check(t, path, object{field: fragment})
		d.reject(t, path, object{field: object{}}, "/"+field, "minProperties")
	}
	payer := object{"member_id": ledgerMember, "amount": 2400}
	patch := object{"payers": []any{payer}}
	d.check(t, path, patch)
	delete(payer, "amount")
	d.reject(t, path, patch, "/payers/0", "required")
}

func TestLedgerRefundWritesOmitComputedHints(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/expenses", "post")
	input := d.example(t, op["requestBody"], "withRefund")
	tax := obj(t, input["tax_refund"])
	delete(tax, "estimated_refund")
	d.check(t, schemas+"NewExpense", input)
	for _, field := range []string{"status", "passport_member_id", "store", "purchase_date", "tax_rate", "tax_included"} {
		partial := maps.Clone(tax)
		delete(partial, field)
		d.reject(t, schemas+"TaxRefundInput", partial, "", "required")
	}
	for _, model := range []string{"NewExpense", "ExpensePatch"} {
		path := schemas + model
		for _, rate := range []string{"0.10", "0.08"} {
			tax["tax_rate"] = rate
			d.check(t, path, input)
		}
		tax["tax_rate"] = "0.09"
		d.reject(t, path, input, "/tax_refund/tax_rate", "enum")
		tax["tax_rate"] = "0.10"
		tax["hints"] = []any{}
		d.reject(t, path, input, "/tax_refund", "additionalProperties")
		delete(tax, "hints")
	}
	patch := object{"tax_refund": object{"status": "refunded", "refunded": object{"amount": 1200, "currency": "JPY"}}}
	d.check(t, schemas+"ExpensePatch", patch)
	obj(t, patch["tax_refund"])["status"] = "done"
	d.reject(t, schemas+"ExpensePatch", patch, "/tax_refund/status", "enum")
}

func TestLedgerRefundHintVariantsAreClosed(t *testing.T) {
	d := load(t)
	const model = schemas + "TaxRefundHint"
	below := object{"kind": "below_threshold", "store_day_total": object{"amount": 4200, "currency": "JPY"},
		"shortfall": object{"amount": 800, "currency": "JPY"}}
	d.check(t, model, below)
	delete(below, "shortfall")
	d.reject(t, model, below, "", "required")
	deadline := object{"kind": "leave_by", "date": "2027-03-30"}
	d.check(t, model, deadline)
	deadline["date"] = "2027-02-29"
	d.reject(t, model, deadline, "/date", "format")
	d.check(t, model, object{"kind": "consumable"})
	d.reject(t, model, object{"kind": "consumable", "message": "sample"}, "", "additionalProperties")
}

func TestLedgerExpenseRequiresEffectiveEvenWithoutConversion(t *testing.T) {
	d := load(t)
	response := ledgerResponse(t, d, "/expenses/{expense_id}", "get", "200")
	expense := d.example(t, response, "default")
	const model = schemas + "Expense"
	d.check(t, model, expense)
	refund := obj(t, expense["tax_refund"])
	hints := refund["hints"]
	delete(refund, "hints")
	d.reject(t, model, expense, "/tax_refund", "required")
	refund["hints"] = hints
	expense["effective"] = nil
	d.check(t, model, expense)
	delete(expense, "effective")
	d.reject(t, model, expense, "", "required")
}

func TestLedgerRateUsesPositivePlainDecimals(t *testing.T) {
	d := load(t)
	response := ledgerResponse(t, d, "/rates/{currency}", "put", "200")
	updated := d.example(t, response, "default")
	for model, instance := range map[string]object{"SetRateBody": {"rate": "0.0485"}, "Rate": updated} {
		path := schemas + model
		for _, good := range []string{"0.0485", "1", "0.000000000001", "999999999999.999999999999"} {
			instance["rate"] = good
			d.check(t, path, instance)
		}
		for _, bad := range []string{"-1", "00.2", "1e3", ".5", "1.", "0.0000000000001", "1000000000000"} {
			instance["rate"] = bad
			d.reject(t, path, instance, "/rate", "pattern")
		}
		for _, zero := range []string{"0", "0.000"} {
			instance["rate"] = zero
			d.reject(t, path, instance, "/rate", "not")
		}
		instance["rate"] = 1
		d.reject(t, path, instance, "/rate", "type")
		delete(instance, "rate")
		d.reject(t, path, instance, "", "required")
	}
	d.reject(t, schemas+"SetRateBody", object{"rate": "0.0485", "currency": "JPY"}, "", "additionalProperties")
}

func TestLedgerTransferIDAndVersionDistinguishSuggestionsFromRecords(t *testing.T) {
	d := load(t)
	transfers, ok := d.example(t, ledgerResponse(t, d, "/settlement", "get", "200"), "default")["transfers"].([]any)
	if !ok || len(transfers) < 2 {
		t.Fatal("expected both a suggestion and a stored transfer")
	}
	suggestion := obj(t, transfers[0])
	stored := obj(t, transfers[1])
	if suggestion["status"] != "suggested" || stored["status"] != "sent" {
		t.Fatal("suggestions must come before marked transfers")
	}
	d.check(t, schemas+"Transfer", suggestion)
	d.check(t, schemas+"Transfer", stored)
	d.check(t, schemas+"StoredTransfer", stored)
	for _, field := range []string{"id", "version"} {
		invalid := maps.Clone(suggestion)
		invalid[field] = stored[field]
		d.reject(t, schemas+"Transfer", invalid, "/"+field, "type")
		delete(invalid, field)
		d.reject(t, schemas+"Transfer", invalid, "", "required")
		invalid = maps.Clone(stored)
		invalid[field] = nil
		d.reject(t, schemas+"StoredTransfer", invalid, "/"+field, "type")
	}
	stored["status"] = "suggested"
	d.reject(t, schemas+"StoredTransfer", stored, "/status", "enum")
}

func TestLedgerTransferStatusComesFromServer(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/transfers", "post")
	response := obj(t, op["responses"])["201"]
	for name, status := range map[string]string{"default": "sent", "unclaimedRecipient": "confirmed"} {
		input := d.example(t, op["requestBody"], name)
		output := d.example(t, response, name)
		if output["status"] != status || output["to_member_id"] != input["to_member_id"] || output["from_member_id"] != input["from_member_id"] {
			t.Errorf("mark transfer %s returned %v", name, output)
		}
		d.check(t, schemas+"NewTransfer", input)
		for _, field := range []string{"from_member_id", "to_member_id", "amount"} {
			incomplete := maps.Clone(input)
			delete(incomplete, field)
			d.reject(t, schemas+"NewTransfer", incomplete, "", "required")
		}
		input["status"] = status
		d.reject(t, schemas+"NewTransfer", input, "", "additionalProperties")
		delete(input, "status")
		obj(t, input["amount"])["amount"] = 0
		d.reject(t, schemas+"NewTransfer", input, "/amount/amount", "minimum")
	}
	confirmation := ledgerResponse(t, d, "/transfers/{transfer_id}/confirm", "post", "200")
	confirmed := d.example(t, confirmation, "default")
	if confirmed["status"] != "confirmed" || confirmed["id"] != d.example(t, response, "default")["id"] {
		t.Error("confirm must update the existing transfer")
	}
}

func TestLedgerResponseFields(t *testing.T) {
	d := load(t)
	models := obj(t, obj(t, d.root["components"])["schemas"])
	const versionFields = "id book_id version created_at updated_at updated_by_member_id "
	for name, fields := range map[string]string{
		"Expense":        versionFields + "date description category amount charged payers split item_id booking_id tax_refund effective attachment_ids",
		"StoredTransfer": versionFields + "from_member_id to_member_id amount status",
		"Rate":           "currency rate version updated_by_member_id updated_at",
		"Balance":        "member_id paid owed net pending_refunds",
		"Payer":          "member_id amount",
		"Split":          "mode parts",
		"TaxRefund":      "status passport_member_id store purchase_date tax_rate tax_included estimated_refund refunded refund_method hints",
	} {
		t.Run(name, func(t *testing.T) { checkFields(t, d, obj(t, models[name]), strings.Fields(fields)) })
	}
}

func TestLedgerMissingCurrenciesAndBudgetRanges(t *testing.T) {
	d := load(t)
	table := d.example(t, ledgerResponse(t, d, "/rates", "get", "200"), "default")
	table["missing"] = []any{"USD"}
	d.check(t, schemas+"RateTable", table)
	table["missing"] = []any{"USD", "USD"}
	d.reject(t, schemas+"RateTable", table, "/missing", "uniqueItems")
	budget := d.example(t, ledgerResponse(t, d, "/budget", "get", "200"), "default")
	total := obj(t, budget["total"])
	total["estimate"] = nil
	d.check(t, schemas+"Budget", budget)
	estimate := object{"min": 1000, "max": 2000, "currency": "CNY"}
	total["estimate"] = estimate
	d.check(t, schemas+"Budget", budget)
	delete(estimate, "max")
	d.reject(t, schemas+"Budget", budget, "/total/estimate", "required")
}
