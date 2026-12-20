//go:build integration

package contract_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/web"
)

const (
	ledgerExpense = `{"amount":{"amount":200,"currency":"CNY"}}`
	ledgerRate    = `{"rate":"0.05"}`
)

func ledgerInput(t *testing.T, data object) string {
	t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func ledgerTransfer(from, to string, amount int) string {
	return fmt.Sprintf(`{"from_member_id":%q,"to_member_id":%q,"amount":{"amount":%d,"currency":"CNY"}}`, from, to, amount)
}

func wantMoney(t *testing.T, row object, field, currency string, amount int) {
	t.Helper()
	wantFields(t, obj(t, row[field]), object{"currency": currency, "amount": amount})
}

func wantLedgerBalance(t *testing.T, row object, member string, paid, owed, net, pending int) {
	t.Helper()
	wantFields(t, row, object{"member_id": member})
	wantMoney(t, row, "paid", "CNY", paid)
	wantMoney(t, row, "owed", "CNY", owed)
	wantMoney(t, row, "net", "CNY", net)
	wantMoney(t, row, "pending_refunds", "CNY", pending)
}

func ledgerRequests(t *testing.T, s *site, a browser, id, me, peer string) []identityRequest {
	t.Helper()
	saved := s.call(t, a, "createExpense", id, ledgerExpense, 201)
	expense := id + "/" + textField(t, saved.body, "id")
	payment := ledgerTransfer(me, peer, 100)
	sent := s.call(t, a, "markTransferSent", id, payment, 201)
	transfer := id + "/" + textField(t, sent.body, "id")
	s.call(t, a, "setRate", id+"/JPY", ledgerRate, 201)
	return []identityRequest{
		{"listExpenses", id, "", ""}, {"createExpense", id, ledgerExpense, ""},
		{"getExpense", expense, "", ""}, {"patchExpense", expense, `{"description":"星原"}`, `"1"`},
		{"deleteExpense", expense, "", `"1"`}, {"listBalances", id, "", ""},
		{"getSettlement", id, "", ""}, {"markTransferSent", id, payment, ""},
		{"confirmTransfer", transfer, "", `"1"`}, {"cancelTransfer", transfer, "", `"1"`},
		{"listRates", id, "", ""}, {"setRate", id + "/JPY", `{"rate":"0.04"}`, `"1"`},
		{"getBudget", id, "", ""}, {"listTaxRefunds", id, "", ""}, {"exportExpensesCSV", id, "", ""},
	}
}

func TestLedgerSessionCSRFAndCrossBookIsolation(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	outside := s.login(t, "团团")
	other := s.call(t, outside, "createBook", "", exampleBook, 201)
	s.call(t, outside, "getBook", textField(t, other.body, "id"), "", 200)
	for _, q := range ledgerRequests(t, s, a, id, me, peer) {
		member := a
		if q.op == "confirmTransfer" {
			member = b
		}
		q.checkAccess(t, s, member, outside)
		if q.op == "setRate" {
			current := rowsOf(t, s.call(t, member, "listRates", id, "", 200).body, "rates", 1)[0]
			wantProblem(t, s.call(t, member, q.op, q.ids, q.body, 409), "version_conflict", object{"current": current})
			wantInvalid(t, s.call(t, member, q.op, q.ids, q.body, 400, "If-Match", "bad"), "If-Match")
			continue
		}
		if q.version != "" {
			wantInvalid(t, s.call(t, member, q.op, q.ids, q.body, 400), "If-Match")
		}
	}
	wantAttention(t, s, outside)
}

func TestLedgerArchivedBookKeepsReadsAndRejectsWrites(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	requests := ledgerRequests(t, s, a, id, me, peer)
	s.call(t, a, "archiveBook", id, "", 200, "If-Match", `"1"`)
	for _, q := range requests {
		t.Run(q.op, func(t *testing.T) {
			method, _ := s.route(t, q.op)
			if method == "GET" {
				s.call(t, a, q.op, q.ids, q.body, 200)
				return
			}
			member := a
			if q.op == "confirmTransfer" {
				member = b
			}
			var headers []string
			if q.version != "" {
				headers = []string{"If-Match", q.version}
			}
			wantProblem(t, s.call(t, member, q.op, q.ids, q.body, 409, headers...), "book_archived", nil)
		})
	}
}

func TestLedgerReferencesMustBelongToThisBook(t *testing.T) {
	s, a, id, me := newItinerary(t)
	_, peer := itineraryPeer(t, s, a, id)
	other := s.call(t, a, "createBook", "", exampleBook, 201)
	book, member := textField(t, other.body, "id"), textField(t, other.body, "me")
	item := s.call(t, a, "createItem", book, itineraryItem, 201)
	booking := s.call(t, a, "createBooking", book, itineraryBooking, 201)
	expense := s.call(t, a, "createExpense", book, ledgerExpense, 201)
	path := id + "/" + textField(t, expense.body, "id")
	wantProblem(t, s.call(t, a, "getExpense", path, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, a, "deleteExpense", path, "", 404, "If-Match", `"1"`), "not_found", nil)
	wantProblem(t, s.call(t, a, "patchExpense", path, `{"category":"shop"}`, 404, "If-Match", `"1"`), "not_found", nil)
	for key, value := range map[string]any{
		"item_id": item.body["id"], "booking_id": booking.body["id"],
		"payers":     []object{{"member_id": member, "amount": 2200}},
		"split":      object{"mode": "subset", "parts": []object{{"member_id": member}}},
		"tax_refund": ledgerRefund(member, 2200),
	} {
		in := object{"amount": object{"amount": 2200, "currency": "JPY"}, key: value}
		wantProblem(t, s.call(t, a, "createExpense", id, ledgerInput(t, in), 404), "not_found", nil)
	}
	for _, in := range []string{ledgerTransfer(me, member, 100), ledgerTransfer(member, peer, 100)} {
		wantProblem(t, s.call(t, a, "markTransferSent", id, in, 404), "not_found", nil)
	}
	rowsOf(t, s.call(t, a, "listExpenses", id, "", 200).body, "items", 0)
	rowsOf(t, s.call(t, a, "getSettlement", id, "", 200).body, "transfers", 0)
	wantFields(t, rowsOf(t, s.call(t, a, "listExpenses", book, "", 200).body, "items", 1)[0], expense.body)
}

func TestLedgerPublicCountryRules(t *testing.T) {
	s := devSite(t)
	rules := s.call(t, browser{}, "getRules", "jp", "", 200).body
	wantFields(t, rules, object{"country": "jp", "verified_at": "2026-12-19", "sources": []any{
		"https://www.mlit.go.jp/kankocho/tax-free/page01_000001_00028.html",
		"https://www.customs.go.jp/kaigairyoko/taxrefund.htm",
	}})
	tax := obj(t, rules["tax_refund"])
	wantFields(t, tax, object{
		"effective_from": "2026-11-01", "leave_within_days": 90, "before_baggage_check": true,
		"goods_required": true, "methods": []any{"kiosk", "visit_japan_web"},
	})
	wantMoney(t, tax, "threshold", "JPY", 5000)
	wantProblem(t, s.call(t, browser{}, "getRules", "zz", "", 404), "not_found", nil)
}

// Inject only the already resolved AI identity. The HTTP adapters, book
// membership, storage and policy decisions are the same as for a browser.
func ledgerAI(t *testing.T, s *site, who browser, book string) *site {
	t.Helper()
	user := textField(t, s.call(t, who, "getMe", "", "", 200).body, "id")
	p := session.Principal{Actor: core.Actor{
		UserID: user, Via: core.MCP, AIConnectionID: core.NewID(),
		Connection: &core.Connection{BookIDs: []string{book}, Write: true},
	}}
	api := web.API{Engine: s.engine, Resolve: func(*http.Request) (session.Principal, error) { return p, nil }}
	h, err := server.New("", "", diagnostic.New(&s.logs, 0, "", ""), s.pool, api.Register)
	if err != nil {
		t.Fatal(err)
	}
	return &site{d: s.d, handler: h.Handler}
}

func TestLedgerAIRespectsPrivacyAndCannotConfirmOrCancelTransfers(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	payer, recipient := ledgerAI(t, s, a, id), ledgerAI(t, s, b, id)
	private := s.call(t, a, "createExpense", id, personalExpense, 201)
	path := id + "/" + textField(t, private.body, "id")
	wantFields(t, payer.call(t, browser{}, "getExpense", path, "", 200).body, private.body)
	wantProblem(t, recipient.call(t, browser{}, "getExpense", path, "", 404), "not_found", nil)
	rowsOf(t, recipient.call(t, browser{}, "listExpenses", id, "", 200).body, "items", 0)
	wantExpenseCSV(t, recipient, browser{}, id)
	sent := s.call(t, a, "markTransferSent", id, ledgerTransfer(me, peer, 100), 201)
	transfer := id + "/" + textField(t, sent.body, "id")
	wantProblem(t, payer.call(t, browser{}, "cancelTransfer", transfer, "", 403, "If-Match", `"1"`), "human_only", nil)
	wantProblem(t, recipient.call(t, browser{}, "confirmTransfer", transfer, "", 403, "If-Match", `"1"`), "human_only", nil)
	wantAttention(t, s, b, transferAlert(id, textField(t, sent.body, "id"), me))
}
