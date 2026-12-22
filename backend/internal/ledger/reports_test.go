package ledger

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestBudgetIncludesRangeParticipantsLegsAndAdvancePurchases(t *testing.T) {
	f := example()
	const early, first, last = "2026-12-05", "2026-12-19", "2026-12-20"
	me, peer := f.Actor.MemberID, f.peer.MemberID
	price := func(n, m int64, c string) core.Data { return core.Data{"min": n, "max": m, "currency": c} }
	f.Seed("item", "", core.Data{"date": first, "type": "shop", "estimate": price(5, 8, "CNY"), "participant_ids": []string{peer, me}})
	f.Seed("item", "", core.Data{"date": last, "type": "food", "estimate": price(2, 3, "JPY"), "estimate_per_person": true})
	f.Seed("item", "", core.Data{"date": first, "type": "stay", "estimate": price(100, 200, "USD")})
	f.Seed("leg", "", core.Data{"date": first, "cost": cny(3)})
	f.Seed("leg", "", core.Data{"date": last, "cost": cny(2), "cost_per_person": true})
	f.Seed("leg", "", core.Data{"date": last})
	f.Seed("item", "", core.Data{"date": last})
	f.add(t, f.Actor, core.Data{"amount": cny(11), "date": early, "category": "shop"})
	f.add(t, f.peer, core.Data{"amount": money(2, "USD"), "date": first, "category": "stay"})
	f.add(t, f.peer, personal(cny(19)))
	want := core.Data{
		"total": core.Data{"estimate": price(32, 45, "CNY"), "actual": cny(11)},
		"by_day": []core.Data{
			{"date": early, "estimate": nil, "actual": cny(11)},
			{"date": first, "estimate": price(8, 11, "CNY"), "actual": cny(0)},
			{"date": last, "estimate": price(24, 34, "CNY"), "actual": cny(0)},
		},
		"by_category": []core.Data{
			{"category": "shop", "estimate": price(5, 8, "CNY"), "actual": cny(11)},
			{"category": "food", "estimate": price(20, 30, "CNY"), "actual": cny(0)},
			{"category": "transport", "estimate": price(7, 7, "CNY"), "actual": cny(0)},
		},
		"by_member": []core.Data{
			{"member_id": me, "estimate": price(16, 23, "CNY"), "actual": cny(6)},
			{"member_id": peer, "estimate": price(16, 22, "CNY"), "actual": cny(5)},
		},
	}
	equal(t, f.read(t, f.Actor, Budget), want)
	equal(t, f.read(t, f.peer, Budget), want)
}

func TestBudgetNeverIncludesAnExpenseWithEitherPrivateMarker(t *testing.T) {
	f := example()
	row := f.add(t, f.Actor, core.Data{"amount": cny(12)})
	r := f.Image.Records[core.Key{Kind: "expense", ID: row.String("id")}]
	r.PrivateTo = f.Actor.UserID
	f.Image.Records[r.Key] = r
	equal(t, core.Object(f.read(t, f.Actor, Budget)["total"])["actual"], cny(0))
	r.PrivateTo = ""
	core.Object(r.Data["split"])["mode"] = "personal"
	f.Image.Records[r.Key] = r
	equal(t, core.Object(f.read(t, f.Actor, Budget)["total"])["actual"], cny(0))
}

func TestBudgetUsesNetCostAndEmptyDaysAndRestrictsEstimates(t *testing.T) {
	f := example()
	const first, last = "2026-12-19", "2026-12-20"
	f.Seed("item", "", core.Data{"date": first, "type": "shop", "estimate": core.Data{"min": 1, "max": 2, "currency": "CNY"}, "participant_ids": []string{f.peer.MemberID}})
	f.add(t, f.Actor, core.Data{"date": first, "amount": yen(110), "category": "shop", "charged": cny(20), "tax_refund": refund(f.peer.MemberID, "refunded", 10)})
	d := f.read(t, f.Actor, Budget)
	equal(t, d["total"], core.Data{"estimate": core.Data{"min": 1, "max": 2, "currency": "CNY"}, "actual": cny(-24)})
	rows, _ := d["by_day"].([]core.Data)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	equal(t, rows[1], core.Data{"date": last, "estimate": nil, "actual": cny(0)})
	people, _ := d["by_member"].([]core.Data)
	if len(people) != 2 {
		t.Fatal(people)
	}
	equal(t, people[0], core.Data{"member_id": f.Actor.MemberID, "estimate": nil, "actual": cny(-12)})
	equal(t, people[1], core.Data{"member_id": f.peer.MemberID, "estimate": core.Data{"min": 1, "max": 2, "currency": "CNY"}, "actual": cny(-12)})
}

func TestRefundsGroupVisiblePurchasesChronologicallyByPassportInLocalUnits(t *testing.T) {
	f := example()
	me, peer := f.Actor.MemberID, f.peer.MemberID
	add := func(date, status, id string, n int64) core.Data {
		return f.add(t, f.Actor, core.Data{"date": date, "amount": yen(11 * n), "tax_refund": refund(id, status, n)})
	}
	got := add("2026-12-20", "refunded", peer, 102)
	failed := add("2026-12-18", "failed", peer, 500)
	waiting := add("2026-12-19", "customs_confirmed", peer, 20)
	tr := refund(peer, "customs_confirmed", 160)
	tr["tax_included"], tr["estimated_refund"] = money(1760, "USD"), money(160, "USD")
	foreign := f.add(t, f.Actor, core.Data{"date": "2026-12-21", "amount": money(1760, "USD"), "tax_refund": tr})
	mine := personal(yen(1100))
	mine["tax_refund"] = refund(me, "pending_customs", 100)
	hidden := f.add(t, f.Actor, mine)
	other := core.Data{"passport_member_id": peer, "expenses": []core.Data{failed, waiting, got, foreign}, "estimated": yen(122), "refunded": yen(101)}
	want := core.Data{"departure_date": "2026-12-20", "rules": "jp", "totals": core.Data{"pending_customs": yen(100), "customs_confirmed": yen(20), "refunded": yen(101)}, "groups": []core.Data{
		{"passport_member_id": me, "expenses": []core.Data{hidden}, "estimated": yen(100), "refunded": yen(0)}, other},
		"refund_summary": core.Data{"shared": wantAmounts(97, 0, 1, 0), "mine": wantAmounts(97, 485, 1, 0)}}
	equal(t, f.read(t, f.Actor, TaxRefunds), want)
	want["groups"] = []core.Data{other}
	core.Object(want["totals"])["pending_customs"] = yen(0)
	core.Object(want["refund_summary"])["mine"] = wantAmounts(0, 0, 0, 0)
	equal(t, f.read(t, f.peer, TaxRefunds), want)
}

func TestRefundAndBudgetAggregatesRejectOutOfRangeTotals(t *testing.T) {
	for _, fn := range []report{TaxRefunds, Budget} {
		f := example()
		for range 2 {
			tr := refund(f.Actor.MemberID, "pending_customs", 1)
			tr["tax_included"], tr["estimated_refund"] = cny(fields.MaxAmount), cny(fields.MaxAmount)
			d := core.Data{"amount": cny(fields.MaxAmount), "tax_refund": tr}
			f.add(t, f.Actor, d)
		}
		f.Seed("book", f.BookID, core.Data{"start_date": "2026-12-19", "end_date": "2026-12-20", "local_currency": "CNY", "settle_currency": "CNY"})
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error { _, e := fn(v); return e })
		if p, ok := errors.AsType[*core.Error](err); !ok || p.Code != core.RuleViolation || p.Rule != "amount_out_of_range" {
			t.Fatal(err)
		}
	}
}

func TestBudgetDiagnosticsIdentifyInvalidDateOrEstimate(t *testing.T) {
	for _, step := range []string{"read budget dates", "read estimate"} {
		f := example()
		if step == "read budget dates" {
			f.Seed("book", f.BookID, core.Data{"start_date": "2026-12-19", "end_date": "2026-02-29"})
		} else {
			f.Seed("item", "", core.Data{"date": "2026-12-19", "type": "shop", "estimate": core.Data{"min": 1, "max": "2", "currency": "JPY"}})
		}
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error { _, e := Budget(v); return e })
		var out bytes.Buffer
		diagnostic.Failure(diagnostic.New(&out, 0, "", ""), "read budget", err)
		if !errors.Is(err, fs.ErrInvalid) || !bytes.Contains(out.Bytes(), []byte(`"modules":["changes","ledger"]`)) || !bytes.Contains(out.Bytes(), []byte(`"steps":["read book","`+step+`"]`)) {
			t.Fatal(out.String())
		}
		t.Log(out.String())
	}
}

func TestExportUsesCurrentUnitsEscapesTextAndFiltersBeforeSerialization(t *testing.T) {
	f := example()
	hidden := personal(yen(1100))
	hidden["date"] = "2026-12-19"
	hidden["tax_refund"] = refund(f.Actor.MemberID, "pending_customs", 100)
	private := f.add(t, f.Actor, hidden)
	a := f.add(t, f.Actor, core.Data{"amount": yen(12), "description": " \t=雾川,\"星原\"\r\n示例之旅", "date": "2026-12-20", "charged": cny(40)})
	b := f.add(t, f.Actor, core.Data{"amount": money(111, "USD"), "date": "2026-12-21"})
	want := [][]string{
		{"id", "date", "description", "category", "amount", "currency", "charged_amount", "charged_currency", "effective_amount", "settle_currency", "split_mode", "tax_refund_status", "payers", "participants"},
		{b.String("id"), "2026-12-21", "", "other", "1.11", "USD", "", "", "", "CNY", "equal", "", "阿树", "阿树、小禾"},
		{a.String("id"), "2026-12-20", "' \t=雾川,\"星原\"\n示例之旅", "other", "12", "JPY", "0.40", "CNY", "0.40", "CNY", "equal", "", "阿树", "阿树、小禾"},
	}
	for _, actor := range []core.Actor{f.peer, f.Actor} {
		if actor.UserID == f.Actor.UserID {
			want = append(want, []string{private.String("id"), "2026-12-19", "", "other", "1100", "JPY", "", "", "53.35", "CNY", "personal", "pending_customs", "阿树", "阿树"})
		}
		if rows := f.csvRows(t, actor); !reflect.DeepEqual(rows, want) {
			t.Fatalf("got %q, want %q", rows, want)
		}
	}
	for _, s := range []string{"@星原", "\ufeff-雾川", "\t+团团", "　＝阿树"} {
		if cell(s) != "'"+s {
			t.Fatal(s)
		}
	}
	if cell("小禾+团团") != "小禾+团团" {
		t.Fatal("escaped ordinary text")
	}
}

func (f *trip) csvRows(t *testing.T, actor core.Actor) [][]string {
	t.Helper()
	var raw []byte
	err := f.Engine.Read(t.Context(), actor, f.BookID, func(v *changes.View) error {
		var exportErr error
		raw, exportErr = CSV(v)
		return exportErr
	})
	if err != nil || !bytes.HasPrefix(raw, []byte("\xef\xbb\xbfid,")) || !bytes.HasSuffix(raw, []byte("\r\n")) {
		t.Fatalf("expected a UTF-8 BOM and CRLF: %v %q", err, raw)
	}
	rows, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestCSVUsesStoredPeopleOrderAndEscapesHistoricalNames(t *testing.T) {
	f := example()
	me, peer := f.Actor.MemberID, f.peer.MemberID
	third := f.Seed("member", "", core.Data{"name": "@星原", "order": 3, "status": "active"}).ID
	f.add(t, f.Actor, core.Data{
		"amount": yen(110), "charged": cny(43), "tax_refund": refund(me, "refunded", 10),
		"payers": []core.Data{{"member_id": peer, "amount": 60}, {"member_id": me, "amount": 50}},
		"split":  core.Data{"mode": "subset", "parts": []core.Data{{"member_id": third}, {"member_id": peer}}},
	})
	payer := f.Image.Records[core.Key{Kind: "member", ID: peer}].Data
	payer["name"], payer["status"] = "=小禾,团团", "left"
	f.Image.Records[core.Key{Kind: "member", ID: third}].Data["status"] = "removed"
	row := f.csvRows(t, f.Actor)[1]
	equal(t, row[4:], []string{"110", "JPY", "0.43", "CNY", "-0.01", "CNY", "subset", "refunded", "'=小禾,团团、阿树", "'@星原、=小禾,团团"})
}

func TestCSVUsesCurrencyPrecisionWithoutRounding(t *testing.T) {
	for _, tc := range []struct {
		currency string
		value    int64
		want     string
	}{
		{"JPY", 10, "10"}, {"HUF", 10, "10"}, {"AMD", 1, "0.01"},
		{"CNY", fields.MaxAmount, "90071992547409.91"}, {"KWD", 1, "0.001"}, {"CLF", 12000, "1.2000"},
	} {
		t.Run(tc.currency, func(t *testing.T) {
			f := example()
			f.add(t, f.Actor, core.Data{"amount": money(tc.value, tc.currency)})
			equal(t, f.csvRows(t, f.Actor)[1][4], tc.want)
		})
	}
}
