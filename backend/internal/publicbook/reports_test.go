package publicbook_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestInvalidRefundOnlySuppressesReportsDependingOnIt(t *testing.T) {
	f := fixture()
	expense(f, "shop", 100, "JPY", "pending_customs", 10).Data["charged"] = amount(25, "CNY")
	purchase := expense(f, "food", 75, "CNY", "customs_confirmed", 4)
	tr := core.Object(purchase.Data["tax_refund"])
	// A mismatched estimate invalidates the refund report, including
	// otherwise valid local purchases. Spending needs only actual refunds.
	tr["estimated_refund"] = amount(4, "JPY")
	body, _ := project(t, f, "live", reports())
	equalJSON(t, body["tax_refunds"], nil)
	equalJSON(t, core.Object(body["spending"])["total"], amount(100, "CNY"))

	tr["status"], tr["refunded"] = "refunded", amount(4, "JPY")
	body, _ = project(t, f, "live", reports())
	equalJSON(t, body["spending"], nil)
	equalJSON(t, body["tax_refunds"], nil)
}
