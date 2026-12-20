package rules

import (
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
)

func TestJapanTaxRulesMatchDatedProductSources(t *testing.T) {
	r := Japan()
	tr := r.TaxRefund
	if r.Country != "jp" || r.VerifiedAt != "2026-12-19" || tr.EffectiveFrom != "2026-11-01" || tr.Threshold != (calc.Money{Amount: 5000, Currency: "JPY"}) || tr.LeaveWithinDays != 90 || !tr.GoodsRequired || !tr.BeforeBaggageCheck || !slices.Equal(tr.Methods, []string{"kiosk", "visit_japan_web"}) {
		t.Fatal(r)
	}
	sources := []string{"https://www.mlit.go.jp/kankocho/tax-free/page01_000001_00028.html", "https://www.customs.go.jp/kaigairyoko/taxrefund.htm"}
	if !slices.Equal(r.Sources, sources) {
		t.Fatal(r.Sources)
	}
	r.Sources[0] = ""
	tr.Methods[0] = ""
	if Japan().Sources[0] == "" || Japan().TaxRefund.Methods[0] == "" {
		t.Fatal("shared mutable rules")
	}
}
