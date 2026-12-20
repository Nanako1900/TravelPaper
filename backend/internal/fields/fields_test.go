package fields

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestMergeNestedPatchKeepsSourceSiblingsAndExplicitNull(t *testing.T) {
	old := core.Data{"place": core.Data{"address": "雾川", "name": "星原"}, "links": []any{"雾川"}}
	got := Merge(old, core.Data{"place": core.Data{"address": nil}, "links": []any{}, "paid": core.Data{"amount": 1}})
	place := core.Object(got["place"])
	if addr, ok := place["address"]; !ok || addr != nil || place.String("name") != "星原" || core.Object(old["place"]).String("address") != "雾川" {
		t.Fatal(got)
	}
	if a, ok := got["links"].([]any); !ok || len(a) != 0 || core.Object(got["paid"])["amount"] != 1 {
		t.Fatal(got)
	}
}

func TestDateAndClockRequireRealLocalComponents(t *testing.T) {
	if !Date("2028-02-29") || !Clock("23:59") || !Clock("00:00") {
		t.Fatal("lost valid local values")
	}
	for _, s := range []string{"2026-02-29", "2026-04-31", "2026-1-09", "2026-12-01Z"} {
		if Date(s) {
			t.Error(s)
		}
	}
	for _, s := range []string{"9:00", "09:0", "24:00", "23:60", "09:00Z"} {
		if Clock(s) {
			t.Error(s)
		}
	}
}

func TestMoneyRequiresBoundedNonNegativeIntegerAndCanonicalCurrency(t *testing.T) {
	for _, amount := range []any{int64(0), json.Number("9007199254740991")} {
		if !Money(core.Data{"amount": amount, "currency": "JPY"}) {
			t.Fatal(amount)
		}
	}
	base := core.Data{"amount": 1, "currency": "CNY"}
	for _, bad := range []core.Data{{"amount": -1}, {"amount": int64(MaxAmount) + 1}, {"amount": json.Number("1.1")}, {"amount": "1"}, {"currency": "cny"}, {"currency": "ZZZ"}, {"other": 0}} {
		if Money(Merge(base, bad)) {
			t.Errorf("accepted %v", bad)
		}
	}
	if Money(nil) || Money(core.Data{"amount": 1}) || Money(core.Data{"currency": "CNY"}) {
		t.Error("missing money fields")
	}
}

func TestURLRejectsMalformedQueryEscapes(t *testing.T) {
	if !URL("https://example.invalid/?q=%25%2F&x=a+b") || URL("https://example.invalid/?q=%xx") ||
		URL("https://example.invalid/?q=1&x=%") {
		t.Fatal("invalid percent escape handling in query")
	}
}

func TestTextCountsRunesAndLinksRejectEmbeddedCredentials(t *testing.T) {
	if !String(" ", 1) || String("", 1) || String("  ", 1) || String(1, 1) {
		t.Fatal("string length boundary")
	}
	if !Text("雾川", 2) || Text("雾川", 1) || Text(1, 2) || Text(" \t", 2) || Text("a\x00", 2) || Text("\xff", 1) {
		t.Fatal("text boundary")
	}
	if !URL("https://example.invalid/雾川") || !URL("http://example.invalid") {
		t.Fatal("valid link")
	}
	for _, s := range []string{"https://", "ftp://example.invalid", "//example.invalid", "https://:80", "https://@example.invalid", "https://example.invalid/a b", "https://example.invalid/\\", "https://example.invalid/%xx", "https://example.invalid/" + strings.Repeat("x", 2048)} {
		if URL(s) {
			t.Errorf("accepted %q", s)
		}
	}
}
