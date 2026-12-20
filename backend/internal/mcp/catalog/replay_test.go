package catalog_test

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger"
)

func TestRestoreTaxRefundDirectAndHeld(t *testing.T) {
	forHoldModes(t, func(t *testing.T, hold bool) {
		f := newTrip()
		f.Engine.CheckSettlement(func(v *changes.View) (bool, error) {
			report, err := ledger.Settlement(v)
			return report.Bool("settled"), err
		})
		pending := f.ok(t, "add_expense", core.Data{"amount": cost(1100), "tax_refund": refund(f.me.MemberID)}, 201)
		snapshot := f.ok(t, "create_snapshot", core.Data{"name": "示例之旅"}, 201)
		change := core.Data{"expense_id": pending["id"], "version": 1, "tax_refund": core.Data{"status": "customs_confirmed"}}
		confirmed := f.ok(t, "set_tax_refund", change, 200)
		number(t, confirmed, "version", 2)
		balances := f.ok(t, "get_balances", nil, 200)
		rows(t, balances, "balances", 2)
		if balances["settled"] != false || core.Object(confirmed["tax_refund"])["status"] != "customs_confirmed" {
			t.Fatal("expected an unsettled shared expense with customs confirmed")
		}

		f.me.Connection.HoldChanges = hold
		change["version"], change["tax_refund"] = 2, core.Data{"status": "pending_customs"}
		for _, tool := range []string{"set_tax_refund", "update_expense"} {
			if problem := f.refused(t, f.me, tool, change, core.RuleViolation); problem.Rule != "invalid_refund_transition" {
				t.Fatalf("%s rejected with rule %q", tool, problem.Rule)
			}
		}
		restore := core.Data{"from": snapshot["id"], "entity": "expense", "entity_id": pending["id"], "version": 2, "field": "tax_refund"}
		if hold {
			confirmRefundRestore(t, f, restore, confirmed)
		} else {
			result := f.ok(t, "restore_change", restore, 200)
			number(t, result, "restored", 1)
			rows(t, result, "skipped", 0)
		}
		current := rows(t, body(f.call(t, f.peer, "list_expenses", nil, 200)), "items", 1)[0]
		number(t, current, "version", 3)
		if current["id"] != pending["id"] || !reflect.DeepEqual(current["tax_refund"], pending["tax_refund"]) {
			t.Fatalf("restored refund = %#v, want snapshot %#v", current["tax_refund"], pending["tax_refund"])
		}
	})
}

func confirmRefundRestore(t *testing.T, f *trip, restore, confirmed core.Data) {
	t.Helper()
	held := f.call(t, f.me, "restore_change", restore, 202)
	if reply := body(held); reply["status"] != "held" || reply["change_set_id"] != held.GroupID {
		t.Fatalf("unexpected held reply %#v", reply)
	}
	visible := rows(t, body(f.call(t, f.peer, "list_expenses", nil, 200)), "items", 1)[0]
	if !reflect.DeepEqual(visible, confirmed) {
		t.Fatalf("expense changed before approval: %#v", visible)
	}
	result, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
	if err != nil || result.Status != 200 || result.GroupID != held.GroupID {
		t.Fatalf("confirmChangeSet = %#v, %v", result, err)
	}
	if group := body(result); group["status"] != "applied" || group["skipped"] != nil {
		t.Errorf("confirmation status = %v, skipped = %#v", group["status"], group["skipped"])
	}
}
