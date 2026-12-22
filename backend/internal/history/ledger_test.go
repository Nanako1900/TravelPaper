package history_test

import (
	"errors"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

func money(n int64, unit string) core.Data { return core.Data{"amount": n, "currency": unit} }
func purchase(n int64, unit string) changes.Command {
	return changes.Command{Name: "createExpense", Input: core.Data{"date": first, "description": "雾川", "amount": money(n, unit)}}
}
func personal(n int64) changes.Command {
	cmd := purchase(n, "CNY")
	cmd.Input["split"] = core.Data{"mode": "personal", "parts": []any{}}
	return cmd
}

func (f *trip) effects(t *testing.T, row core.Data, receivable int64) {
	t.Helper()
	rows := array(t, row, "balance_effects")
	got := core.Data{}
	for _, effect := range rows {
		got[effect.String("member_id")] = effect["delta"]
	}
	if len(rows) != 2 {
		t.Fatalf("expected two effects %v", rows)
	}
	same(t, got, core.Data{f.Actor.MemberID: money(receivable, "CNY"), f.peer.Actor.MemberID: money(-receivable, "CNY")})
}

func TestRatesAndExpensesRevalueExactlyOnceAndBudgetsUseBothViews(t *testing.T) {
	f := setup()
	f.run(t, f.Request(), changes.Command{Name: "setRate", Target: "JPY", Input: core.Data{"rate": "0.03"}})
	f.run(t, f.Request(), purchase(100, "JPY"))
	edited := id(f.run(t, f.Request(), purchase(200, "JPY")))
	f.run(t, f.Request(), changes.Command{Name: "createItem", Input: core.Data{"title": "雾川", "date": first,
		"estimate": core.Data{"currency": "JPY", "min": 10, "max": 20}, "estimate_per_person": true}})
	source := f.save(t)
	f.run(t, f.ai, changes.Command{Name: "setRate", Target: "JPY", Version: number(1), Input: core.Data{"rate": "0.05"}})
	f.run(t, f.Request(), changes.Command{Name: "patchExpense", Target: edited, Version: number(1), Input: core.Data{"amount": money(300, "JPY")}})
	budget := core.Data{
		"before": core.Data{"estimate": core.Data{"min": 60, "max": 120, "currency": "CNY"}, "actual": money(900, "CNY")},
		"after":  core.Data{"estimate": core.Data{"min": 100, "max": 200, "currency": "CNY"}, "actual": money(2000, "CNY")},
	}
	report := f.diff(t, f.Actor, source, "", false)
	same(t, core.Object(report["summary"])["budget"], budget)
	f.effects(t, entry(t, report, "ledger", edited), 450)
	ai := f.diff(t, f.Actor, source, "", true)
	same(t, core.Object(ai["summary"])["budget"], budget)
	rows := entries(t, ai, "ledger")
	if len(rows) != 1 || rows[0]["entity"] != "rate" {
		t.Fatalf("wrong rate filter %v", rows)
	}
	f.effects(t, rows[0], 100)
	same(t, rows[0]["fields"], []core.Data{{"name": "rate", "before": "0.03", "after": "0.05"}})
	checkRestore(t, f.run(t, f.Request(), changes.Command{Name: "restoreSnapshot", Target: source, Input: core.Data{"scopes": []string{"ledger"}}}), 2)
	same(t, f.diff(t, f.Actor, source, "", false)["sections"], []core.Data{})
}

func TestEstimatedRefundOverflowDoesNotChangeActualBalanceEffects(t *testing.T) {
	f := setup()
	empty := f.save(t)
	cmd := purchase(fields.MaxAmount, "JPY")
	cmd.Input["charged"] = money(100, "CNY")
	cmd.Input["tax_refund"] = core.Data{
		"status": "customs_confirmed", "passport_member_id": f.Actor.MemberID,
		"store": "雾川", "purchase_date": first, "tax_rate": "0.10",
		"tax_included": money(fields.MaxAmount, "JPY"),
	}
	cost := f.run(t, f.Request(), cmd)
	f.run(t, f.Request(), cmd)
	charged := f.save(t)
	// Each estimate fits at this rate, but their sum is out of range.
	// Both settled card charges stay fixed across the rate change.
	f.run(t, f.Request(), changes.Command{Name: "setRate", Target: "JPY", Input: core.Data{"rate": "0.10"}})
	f.effects(t, entry(t, f.diff(t, f.Actor, empty, "", false), "ledger", id(cost)), 50)
	rows := entries(t, f.diff(t, f.Actor, charged, "", false), "ledger")
	if len(rows) != 1 || rows[0]["entity"] != "rate" {
		t.Fatal("expected just the changed rate")
	}
	same(t, rows[0]["balance_effects"], []core.Data{})
}

func TestSettlementProtectsWholeLedgerSingleAndGroupRestore(t *testing.T) {
	f := setup()
	src := f.save(t)
	cost := f.run(t, f.Request(), purchase(200, "CNY"))
	sameGroup := f.Request()
	sameGroup.GroupID = cost.GroupID
	f.run(t, sameGroup, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川"}})
	sent := f.run(t, f.peer, changes.Command{Name: "markTransferSent", Input: core.Data{
		"from_member_id": f.peer.Actor.MemberID, "to_member_id": f.Actor.MemberID, "amount": money(100, "CNY"),
	}})
	pending := entry(t, f.diff(t, f.Actor, src, "", false), "ledger", id(sent))
	same(t, pending["balance_effects"], []core.Data{})
	f.run(t, f.Request(), changes.Command{Name: "confirmTransfer", Target: id(sent), Version: number(1)})
	report := f.diff(t, f.Actor, src, "", false)
	f.effects(t, entry(t, report, "ledger", id(cost)), 100)
	f.effects(t, entry(t, report, "ledger", id(sent)), -100)
	skipCost := skipped("expense", id(cost), "settled")
	skipTransfer := skipped("transfer", id(sent), "settled")
	all := changes.Command{Name: "restoreSnapshot", Target: src, Input: core.Data{"scopes": []any{"ledger"}}}
	checkRestore(t, f.run(t, f.Request(), all), 0, skipCost, skipTransfer)
	checkRestore(t, f.run(t, f.Request(), single(src, "expense", id(cost), 1)), 0, skipCost)
	checkRestore(t, f.run(t, f.ai, single(src, "transfer", id(sent), 2)), 0, skipTransfer)
	group := changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": cost.GroupID}}
	checkRestore(t, f.run(t, f.Request(), group), 1, skipCost)
	checkRestore(t, f.run(t, f.Request(), group), 0, skipCost)
	if f.row("day", first).Data["city"] != nil || f.row("expense", id(cost)).DeletedAt != nil ||
		f.row("transfer", id(sent)).Data.String("status") != "confirmed" {
		t.Fatal("settled amounts changed or unrelated day not restored")
	}
}

func TestPrivateExpenseAndAssociatedSnapshotRemainOwnerOnly(t *testing.T) {
	f := setup()
	manual := f.save(t)
	source := id(f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: manual}))
	secret := f.run(t, f.ai, personal(12345))
	pre := f.Image.Groups[secret.GroupID].PreSnapshotID
	ai := f.peer.Actor
	ai.Via, ai.Connection, ai.AIConnectionID = core.MCP, f.ai.Actor.Connection, core.NewID()
	for _, a := range []core.Actor{f.peer.Actor, ai} {
		report := f.diff(t, a, source, "", false)
		same(t, report["sections"], []core.Data{})
		if core.Object(report["summary"])["total"] != 0 {
			t.Fatal("private entry counted by compare")
		}
		f.read(t, a, func(v *changes.View) {
			base := history.Baseline(v)
			if base["changes_since"] != 0 || base["ai_changes_since"] != 0 || len(array(t, base, "highlights")) != 0 {
				t.Fatalf("private highlight %v", base)
			}
			page, err := history.List(v, "", 1)
			items := array(t, page, "items")
			if err != nil || len(items) != 1 || items[0]["id"] != source || items[0]["diff_to_now"] != 0 || page["next_cursor"] != source {
				t.Fatalf("private snapshot pagination %v %v", page, err)
			}
			page, err = history.List(v, pre, 1)
			expectMissing(t, page, err)
			out, cause := history.Compare(v, pre, "", false)
			expectMissing(t, out, cause)
		})
		req := changes.Request{BookID: f.BookID, Actor: a}
		f.reject(t, req, single(source, "expense", id(secret), 0), core.NotFound, "")
		f.reject(t, req, changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": secret.GroupID}}, core.NotFound, "")
	}
	checkRestore(t, f.run(t, f.peer, changes.Command{Name: "restoreSnapshot", Target: source, Input: core.Data{"scopes": []any{"ledger"}}}), 0)
	if f.row("expense", id(secret)).DeletedAt != nil {
		t.Fatal("peer changed personal expense")
	}
	owner := f.diff(t, f.Actor, source, "", true)
	same(t, entry(t, owner, "ledger", id(secret))["balance_effects"], []core.Data{})
	same(t, core.Object(core.Object(owner["summary"])["budget"])["after"], core.Data{"estimate": nil, "actual": money(0, "CNY")})
	checkRestore(t, f.run(t, f.Request(), single(source, "expense", id(secret), 1)), 1)
	if f.row("expense", id(secret)).DeletedAt == nil {
		t.Fatal("owner could not restore personal ledger")
	}
}

func TestPartialExpenseRestoreCannotBreakPayerTotal(t *testing.T) {
	f := setup()
	cost := id(f.run(t, f.Request(), purchase(201, "CNY")))
	src := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "patchExpense", Target: cost, Version: number(1), Input: core.Data{"amount": money(401, "CNY")}})
	cmd := single(src, "expense", cost, 2)
	cmd.Input["field"] = "amount"
	checkRestore(t, f.run(t, f.Request(), cmd), 0, skipped("expense", cost, "conflict"))
	same(t, f.row("expense", cost).Data["amount"], money(401, "CNY"))
	delete(cmd.Input, "field")
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	same(t, f.row("expense", cost).Data["amount"], money(201, "CNY"))
}

func TestAddingRateLeavesAlreadyChargedCostsAlone(t *testing.T) {
	f := setup()
	charged := purchase(200, "JPY")
	charged.Input["charged"] = money(600, "CNY")
	f.run(t, f.Request(), charged)
	waiting := id(f.run(t, f.Request(), purchase(100, "JPY")))
	src := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "setRate", Target: "JPY", Input: core.Data{"rate": "0.05"}})
	f.run(t, f.Request(), changes.Command{Name: "patchExpense", Target: waiting, Version: number(1), Input: core.Data{"description": "星原"}})
	to := f.save(t)
	for _, pair := range []struct {
		from, to string
		sign     int64
	}{{src, to, 1}, {to, src, -1}} {
		report := f.diff(t, f.Actor, pair.from, pair.to, false)
		for _, line := range entries(t, report, "ledger") {
			switch line.String("entity") {
			case "rate":
				f.effects(t, line, pair.sign*250)
			case "expense":
				same(t, line["balance_effects"], []core.Data{})
			}
		}
	}
}

func TestOutOfRangeBudgetOrNetDeltaNeverReturnsAPartialComparison(t *testing.T) {
	f := setup()
	check := func(from, to, step string) {
		t.Helper()
		f.read(t, f.Actor, func(v *changes.View) {
			data, err := history.Compare(v, from, to, false)
			p, ok := errors.AsType[*core.Error](err)
			if !ok || data != nil || p.Code != core.RuleViolation || p.Rule != "amount_out_of_range" {
				t.Fatalf("missing range error or partial data: %v %v", data, p)
			}
			trace, traced := errors.AsType[*diagnostic.StepError](err)
			if !traced || trace.Module != "history" || trace.Step != step {
				t.Fatalf("missing history step %s", step)
			}
		})
	}
	cmd := purchase(fields.MaxAmount, "CNY")
	cmd.Input["split"] = core.Data{"mode": "subset", "parts": []core.Data{{"member_id": f.peer.Actor.MemberID}}}
	row := id(f.run(t, f.Request(), cmd))
	from := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "patchExpense", Target: row, Version: number(1), Input: core.Data{
		"payers": []core.Data{{"member_id": f.peer.Actor.MemberID, "amount": fields.MaxAmount}},
		"split":  core.Data{"mode": "subset", "parts": []core.Data{{"member_id": f.Actor.MemberID}}},
	}})
	to := f.save(t)
	check(from, to, "compare balance effects")
	check(to, from, "compare balance effects")
	f.run(t, f.Request(), purchase(1, "CNY"))
	check(to, "now", "compare budgets")
	check(f.save(t), to, "compare budgets")
}

func TestConfirmedTransferProtectedEvenWhenNewerSpendingIsOutstanding(t *testing.T) {
	f := setup()
	source := f.save(t)
	sent := f.run(t, f.peer, changes.Command{Name: "markTransferSent", Input: core.Data{
		"from_member_id": f.peer.Actor.MemberID, "to_member_id": f.Actor.MemberID, "amount": money(1, "CNY"),
	}})
	f.run(t, f.Request(), changes.Command{Name: "confirmTransfer", Target: id(sent), Version: number(1)})
	f.run(t, f.Request(), purchase(100, "CNY"))
	cmd := single(source, "transfer", id(sent), 2)
	checkRestore(t, f.run(t, f.peer, cmd), 0, skipped("transfer", id(sent), "settled"))
	group := changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": sent.GroupID}}
	checkRestore(t, f.run(t, f.peer, group), 0, skipped("transfer", id(sent), "settled"))
}

func TestOpeningSnapshotUsesOppositeCurrencyBeforeBookExists(t *testing.T) {
	f := setup()
	books.Register(f.Engine)
	f.ai.BookID = ""
	f.ai.Actor.Account = &core.User{ID: f.Actor.UserID, DisplayName: "阿树"}
	f.ai.Actor.Connection.CanCreateBooks = true
	created := f.run(t, f.ai, changes.Command{Name: "createBook", Input: core.Data{"title": "示例之旅", "start_date": first,
		"end_date": last, "timezone": "UTC", "local_currency": "CNY", "settle_currency": "JPY", "member_names": []any{"小禾"}}})
	f.BookID = id(created)
	open := f.Image.Groups[created.GroupID].PreSnapshotID
	if open == "" || len(f.Image.Snapshots[open].Records) != 0 {
		t.Fatal("expected empty before image for AI opening")
	}
	f.run(t, f.Request(), purchase(201, "JPY"))
	to := f.save(t)
	empty := core.Data{"estimate": nil, "actual": money(0, "JPY")}
	cost := core.Data{"estimate": nil, "actual": money(201, "JPY")}
	for _, test := range []struct {
		from, to      string
		before, after core.Data
	}{
		{open, "now", empty, cost}, {to, open, cost, empty}, {open, open, empty, empty},
	} {
		diff := f.diff(t, f.Actor, test.from, test.to, false)
		same(t, core.Object(diff["summary"])["budget"], core.Data{"before": test.before, "after": test.after})
	}
}
