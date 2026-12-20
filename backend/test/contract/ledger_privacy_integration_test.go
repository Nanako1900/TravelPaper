//go:build integration

package contract_test

import (
	"bytes"
	"encoding/csv"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const personalExpense = `{"date":"2026-12-03","description":"星原","amount":{"amount":123,"currency":"USD"},"split":{"mode":"personal","parts":[]}}`

func wantExpenseCSV(t *testing.T, s *site, viewer browser, id string, rows ...[]string) {
	t.Helper()
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, s.request(t, viewer, "exportExpensesCSV", id, ""))
	r := s.check(t, "exportExpensesCSV", w, 200)
	if r.header.Get("Content-Type") != "text/csv; charset=utf-8" || r.header.Get("Cache-Control") != "no-store" ||
		r.header.Get("Content-Length") != strconv.Itoa(w.Body.Len()) || !utf8.Valid(w.Body.Bytes()) {
		t.Fatal("expected an uncached UTF-8 CSV download with a matching byte length")
	}
	data, ok := bytes.CutPrefix(w.Body.Bytes(), []byte("\uFEFF"))
	if !ok {
		t.Fatal("expected UTF-8 BOM before CSV header")
	}
	columns := strings.Fields("id date description category amount currency charged_amount charged_currency effective_amount settle_currency split_mode tax_refund_status payers participants")
	got, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || !reflect.DeepEqual(got, append([][]string{columns}, rows...)) {
		t.Fatal("unexpected CSV header, row count or values")
	}
}

func TestLedgerCSVQuotesDescriptionsAndPreservesChargeCurrency(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	const input = `{"date":"2026-12-01","description":"=雾川,\"星原\"\n示例之旅","amount":{"amount":100,"currency":"JPY"},"charged":{"amount":530,"currency":"CNY"}}`
	private := s.call(t, a, "createExpense", id, personalExpense, 201)
	// A private expense must not prevent a peer changing the settlement currency.
	s.call(t, b, "patchBook", id, `{"settle_currency":"GBP"}`, 200, "If-Match", `"1"`)
	path := id + "/" + textField(t, private.body, "id")
	s.call(t, a, "patchExpense", path, `{"charged":{"amount":99,"currency":"GBP"}}`, 200, "If-Match", `"1"`)
	s.call(t, b, "patchBook", id, `{"settle_currency":"CNY"}`, 200, "If-Match", `"2"`)
	shared := s.call(t, b, "createExpense", id, input, 201)
	first := []string{textField(t, private.body, "id"), "2026-12-03", "星原", "other", "1.23", "USD", "0.99", "GBP", "", "CNY", "personal", "", "阿树", "阿树"}
	second := []string{textField(t, shared.body, "id"), "2026-12-01", "'=雾川,\"星原\"\n示例之旅", "other", "100", "JPY", "5.30", "CNY", "5.30", "CNY", "equal", "", "小禾", "阿树、小禾"}
	wantExpenseCSV(t, s, a, id, first, second)
	wantExpenseCSV(t, s, b, id, second)
	t.Log("CSV UTF-8 BOM, 14 columns, USD 1.23 / GBP 0.99 private row only in owner export, JPY 100 / CNY 5.30 shared row in both")
	wantRule(t, s.call(t, b, "patchBook", id, `{"settle_currency":"GBP"}`, 422, "If-Match", `"3"`), "settle_currency_locked")
}

func TestLedgerCSVPreservesExactDecimalsAndSavedNameOrder(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	guest := textField(t, s.call(t, a, "createMember", id, `{"name":"+团团"}`, 201).body, "id")
	// Dividing this integer by 100 in float64 rounds its last cent up.
	large := object{
		"date": "2026-12-03", "amount": object{"amount": 9007199254740990, "currency": "CNY"},
		"payers": []object{{"member_id": peer, "amount": 1}, {"member_id": me, "amount": 9007199254740989}},
		"split":  object{"mode": "subset", "parts": []object{{"member_id": guest}, {"member_id": peer}}},
	}
	first := s.call(t, a, "createExpense", id, ledgerInput(t, large), 201)
	// Use the current book name, including formula protection on both new columns.
	s.call(t, b, "patchMember", id+"/"+peer, `{"name":"=小禾"}`, 200, "If-Match", `"1"`)
	s.call(t, b, "leaveBook", id, "", 200, "If-Match", `"2"`)
	const input = `{"date":"2026-12-02","amount":{"amount":7,"currency":"KWD"},"charged":{"amount":9,"currency":"CNY"}}`
	second := s.call(t, a, "createExpense", id, input, 201)
	s.call(t, a, "setRate", id+"/JPY", ledgerRate, 201)
	refund := ledgerRefund(me, 100)
	refund["status"], refund["refunded"] = "refunded", object{"amount": 1, "currency": "JPY"}
	third := s.call(t, a, "createExpense", id, ledgerInput(t, object{
		"date": "2026-12-01", "amount": refund["tax_included"], "tax_refund": refund,
		"charged": object{"amount": 4, "currency": "CNY"},
	}), 201)
	wantExpenseCSV(t, s, a, id,
		[]string{textField(t, first.body, "id"), "2026-12-03", "", "other", "90071992547409.90", "CNY", "", "", "90071992547409.90", "CNY", "subset", "", "'=小禾、阿树", "'+团团、=小禾"},
		[]string{textField(t, second.body, "id"), "2026-12-02", "", "other", "0.007", "KWD", "0.09", "CNY", "0.09", "CNY", "equal", "", "阿树", "阿树、+团团"},
		[]string{textField(t, third.body, "id"), "2026-12-01", "", "other", "100", "JPY", "0.04", "CNY", "-0.01", "CNY", "equal", "refunded", "阿树", "阿树、+团团"})
	t.Log("CSV preserved CNY 90071992547409.90, KWD 0.007 and effective CNY -0.01, both name columns follow saved order with formula protection")
}

func TestLedgerCSVEscapesMemberSeparatorsAndBackslashesInBothColumns(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, book)
	// An embedded separator, a literal backslash next to a separator and
	// a trailing backslash must all survive the outer CSV quoting.
	s.call(t, a, "patchMember", book+"/"+me, `{"name":"=阿、树\\"}`, 200, "If-Match", `"1"`)
	s.call(t, b, "patchMember", book+"/"+peer, `{"name":"+小\\、禾"}`, 200, "If-Match", `"1"`)
	saved := s.call(t, a, "createExpense", book, ledgerInput(t, object{
		"date": "2026-12-01", "amount": object{"amount": 200, "currency": "CNY"},
		"payers": []object{{"member_id": peer, "amount": 100}, {"member_id": me, "amount": 100}},
	}), 201)
	wantExpenseCSV(t, s, b, book, []string{
		textField(t, saved.body, "id"), "2026-12-01", "", "other", "2.00", "CNY", "", "", "2.00", "CNY", "equal", "",
		`'+小\\\、禾、=阿\、树\\`, `'=阿\、树\\、+小\\\、禾`,
	})
}

func wantExpenseQueryError(t *testing.T, s *site, viewer browser, ids, field string) {
	t.Helper()
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, s.request(t, viewer, "listExpenses", ids, ""))
	s.queryError(t, w, field)
}

func TestLedgerPrivateExpenseDoesNotChangePeerReportsOrRefundHints(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	s.call(t, a, "setRate", id+"/JPY", ledgerRate, 201)
	in := object{"date": "2026-12-01", "category": "food", "amount": object{"amount": 2200, "currency": "JPY"}, "tax_refund": ledgerRefund(me, 2200)}
	shared := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	sharedID := textField(t, shared.body, "id")
	wantRefundHints(t, shared.body)
	baseline := map[string]object{}
	for _, op := range []string{"listExpenses", "listChanges", "listTrash", "listRates", "getBudget", "listBalances", "getSettlement", "listTaxRefunds"} {
		baseline[op] = s.call(t, b, op, id, "", 200).body
	}
	// The same passport, store and day cross the threshold only for the owner.
	in["split"] = object{"mode": "personal", "parts": []any{}}
	in["date"], in["category"], in["description"] = "2026-12-02", "shop", "雾川"
	in["amount"], in["tax_refund"] = object{"amount": 3300, "currency": "JPY"}, ledgerRefund(me, 3300)
	private := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	usd := s.call(t, a, "createExpense", id, personalExpense, 201)
	for op, before := range baseline {
		t.Run(op, func(t *testing.T) {
			wantFields(t, s.call(t, b, op, id, "", 200).body, before)
		})
	}
	wantFields(t, s.call(t, b, "getExpense", id+"/"+sharedID, "", 200).body, shared.body)
	wantProblem(t, s.call(t, b, "deleteExpense", id+"/"+sharedID, "", 409, "If-Match", `"2"`), "version_conflict", object{"current": shared.body})
	wantAttention(t, s, b)
	wantAttention(t, s, a)
	wantFields(t, s.call(t, a, "listRates", id, "", 200).body, object{"missing": []any{"USD"}})
	wantFields(t, s.call(t, a, "getBudget", id, "", 200).body, baseline["getBudget"])
	balances := s.call(t, a, "listBalances", id, "", 200).body
	wantMoney(t, balances, "my_spent", "CNY", 22000)
	wantMoney(t, balances, "pending_refunds", "CNY", 2500)
	wantFields(t, balances, object{"balances": baseline["listBalances"]["balances"]})
	wantRefundTotals(t, s.call(t, a, "listTaxRefunds", id, "", 200).body, 500, 0, 0)
	filtered := s.call(t, a, "listExpenses", id+"?category=food", "", 200).body
	hints := obj(t, rowsOf(t, filtered, "items", 1)[0]["tax_refund"])
	wantFields(t, hints, object{"hints": []any{object{"kind": "leave_by", "date": "2027-03-01"}, object{"kind": "consumable"}}})
	common := []string{sharedID, "2026-12-01", "", "food", "2200", "JPY", "", "", "110.00", "CNY", "equal", "pending_customs", "阿树", "阿树、小禾"}
	wantExpenseCSV(t, s, b, id, common)
	wantExpenseCSV(t, s, a, id,
		[]string{textField(t, usd.body, "id"), "2026-12-03", "星原", "other", "1.23", "USD", "", "", "", "CNY", "personal", "", "阿树", "阿树"},
		[]string{textField(t, private.body, "id"), "2026-12-02", "雾川", "shop", "3300", "JPY", "", "", "165.00", "CNY", "personal", "pending_customs", "阿树", "阿树"}, common)
}

func wantHiddenExpense(t *testing.T, s *site, b browser, id, expense string) {
	t.Helper()
	for _, key := range []string{expense, core.NewID()} {
		path := id + "/" + key
		wantProblem(t, s.call(t, b, "getExpense", path, "", 404), "not_found", nil)
		for _, version := range []string{`"1"`, `"2"`} {
			wantProblem(t, s.call(t, b, "patchExpense", path, `{"description":"示例之旅"}`, 404, "If-Match", version), "not_found", nil)
			wantProblem(t, s.call(t, b, "deleteExpense", path, "", 404, "If-Match", version), "not_found", nil)
		}
		wantExpenseQueryError(t, s, b, id+"?cursor="+key, "cursor")
	}
}

func wantHiddenGroup(t *testing.T, s *site, b browser, id, group string) {
	t.Helper()
	for _, key := range []string{group, core.NewID()} {
		wantProblem(t, s.call(t, b, "getChangeSet", id+"/"+key, "", 404), "not_found", nil)
		wantProblem(t, s.call(t, b, "listChanges", id+"?cursor="+key, "", 404), "not_found", nil)
		wantProblem(t, s.call(t, b, "revertChangeSet", id+"/"+key, "", 404), "not_found", nil)
		wantProblem(t, s.call(t, b, "createExpense", id, ledgerExpense, 404, "X-Change-Set", key), "not_found", nil)
	}
}

func TestLedgerPrivateEditsHistoryTrashAndRecovery(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	before := s.call(t, b, "listChanges", id, "", 200).body
	first := s.call(t, a, "createExpense", id, personalExpense, 201)
	key := textField(t, first.body, "id")
	path := id + "/" + key
	const rename = `{"description":"雾川"}`
	edited := s.call(t, a, "patchExpense", path, rename, 200, "If-Match", `"1"`)
	wantFields(t, edited.body, object{"description": "雾川", "version": 2})
	wantHiddenExpense(t, s, b, id, key)
	wantProblem(t, s.call(t, a, "deleteExpense", path, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": edited.body})
	wantAttention(t, s, b)
	wantAttention(t, s, a)
	deleted := s.call(t, a, "deleteExpense", path, "", 204, "If-Match", `"2"`)
	wantProblem(t, s.call(t, a, "getExpense", path, "", 404), "not_found", nil)
	for i, saved := range []reply{first, edited, deleted} {
		op := rowsOf(t, itineraryChange(t, s, a, id, saved), "ops", 1)[0]
		wantFields(t, op, object{"entity": "expense", "entity_id": key, "action": []string{"create", "update", "delete"}[i]})
		wantHiddenGroup(t, s, b, id, saved.header.Get("X-Change-Set"))
	}
	trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	wantFields(t, trash, object{"entity": "expense", "entity_id": key, "title": "雾川", "deleted_by_member_id": me})
	rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 0)
	entry := textField(t, trash, "id")
	for _, target := range []string{entry, core.NewID()} {
		wantProblem(t, s.call(t, b, "listTrash", id+"?cursor="+target, "", 404), "not_found", nil)
		wantProblem(t, s.call(t, b, "restoreTrashEntry", id+"/"+target, "", 404), "not_found", nil)
	}
	recovered := s.call(t, a, "restoreTrashEntry", id+"/"+entry, "", 200)
	wantFields(t, recovered.body, object{"id": key, "version": 4, "description": "雾川", "split": edited.body["split"]})
	wantFields(t, s.call(t, a, "getExpense", path, "", 200).body, recovered.body)
	wantRule(t, s.call(t, a, "restoreTrashEntry", id+"/"+entry, "", 422), "already_exists")
	wantProblem(t, s.call(t, b, "restoreTrashEntry", id+"/"+entry, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, b, "getExpense", path, "", 404), "not_found", nil)
	wantHiddenGroup(t, s, b, id, recovered.header.Get("X-Change-Set"))
	wantFields(t, s.call(t, b, "listChanges", id, "", 200).body, before)
	rowsOf(t, s.call(t, b, "listExpenses", id, "", 200).body, "items", 0)
}

func TestLedgerMixedGroupHidesPrivateOperationsAndTheirReversal(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	shared := s.call(t, a, "createExpense", id, ledgerExpense, 201)
	group := shared.header.Get("X-Change-Set")
	before := itineraryChange(t, s, b, id, shared)
	wantFields(t, before, object{"op_count": 1, "status": "applied"})
	private := s.call(t, a, "createExpense", id, personalExpense, 201, "X-Change-Set", group)
	if private.header.Get("X-Change-Set") != group {
		t.Fatal("expected both expenses in the requested group")
	}
	both := rowsOf(t, itineraryChange(t, s, a, id, shared), "ops", 2)
	wantFields(t, both[1], object{"entity_id": private.body["id"], "title": "星原"})
	wantFields(t, itineraryChange(t, s, b, id, shared), before)
	pick := ledgerInput(t, object{"op_ids": []any{both[1]["id"]}})
	wantInvalid(t, s.call(t, b, "revertChangeSet", id+"/"+group, pick, 400), "op_ids")
	undo := s.call(t, a, "revertChangeSet", id+"/"+group, pick, 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"op_id": both[1]["id"], "outcome": "reverted", "reason": nil})
	wantFields(t, itineraryChange(t, s, a, id, shared), object{"status": "partially_reverted"})
	wantFields(t, itineraryChange(t, s, b, id, shared), before)
	rowsOf(t, s.call(t, b, "listChanges", id+"?status=partially_reverted", "", 200).body, "items", 0)
	wantHiddenGroup(t, s, b, id, undo.header.Get("X-Change-Set"))
	wantFields(t, rowsOf(t, s.call(t, b, "listExpenses", id, "", 200).body, "items", 1)[0], shared.body)
}

func TestLedgerRepeatedPublicUndoCannotRevealPrivateRemainder(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	for _, mixed := range []bool{false, true} {
		shared := s.call(t, a, "createExpense", id, ledgerExpense, 201)
		group := shared.header.Get("X-Change-Set")
		if mixed {
			s.call(t, a, "createExpense", id, personalExpense, 201, "X-Change-Set", group)
		}
		op := rowsOf(t, itineraryChange(t, s, b, id, shared), "ops", 1)[0]
		pick := ledgerInput(t, object{"op_ids": []any{op["id"]}})
		path := id + "/" + group
		undo := s.call(t, b, "revertChangeSet", path, pick, 200)
		wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"op_id": op["id"], "outcome": "reverted"})
		wantFields(t, itineraryChange(t, s, b, id, shared), object{"status": "reverted", "op_count": 1})
		for _, body := range []string{pick, ""} {
			wantRule(t, s.call(t, b, "revertChangeSet", path, body, 422), "not_applied")
		}
		if mixed {
			wantFields(t, itineraryChange(t, s, a, id, shared), object{"status": "partially_reverted", "op_count": 2})
			left := s.call(t, a, "revertChangeSet", path, "", 200)
			wantFields(t, rowsOf(t, left.body, "results", 1)[0], object{"outcome": "reverted"})
			wantHiddenGroup(t, s, b, id, left.header.Get("X-Change-Set"))
		}
	}
}

func TestLedgerPrivateOwnerAndVisibilityAreImmutable(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	booking := s.call(t, b, "createBooking", id, itineraryBooking, 201)
	private := s.call(t, a, "createExpense", id, personalExpense, 201)
	path := id + "/" + textField(t, private.body, "id")
	tr := ledgerRefund(peer, 123)
	tr["tax_included"] = object{"amount": 123, "currency": "USD"}
	for key, changed := range map[string]any{
		"payers":     []object{{"member_id": peer, "amount": 123}},
		"split":      object{"parts": []object{{"member_id": peer}}},
		"booking_id": booking.body["id"], "tax_refund": tr,
	} {
		in := ledgerInput(t, object{key: changed})
		wantRule(t, s.call(t, a, "patchExpense", path, in, 422, "If-Match", `"1"`), "personal_is_mine")
	}
	shared := s.call(t, a, "createExpense", id, ledgerExpense, 201)
	common := id + "/" + textField(t, shared.body, "id")
	wantRule(t, s.call(t, a, "patchExpense", path, `{"split":{"mode":"equal"}}`, 422, "If-Match", `"1"`), "expense_visibility_fixed")
	wantRule(t, s.call(t, a, "patchExpense", common, `{"split":{"mode":"personal","parts":[]}}`, 422, "If-Match", `"1"`), "expense_visibility_fixed")
	wantFields(t, s.call(t, a, "getExpense", path, "", 200).body, private.body)
	wantFields(t, s.call(t, b, "getExpense", common, "", 200).body, shared.body)
	wantFields(t, rowsOf(t, s.call(t, b, "listBookings", id, "", 200).body, "items", 1)[0], booking.body)
}
