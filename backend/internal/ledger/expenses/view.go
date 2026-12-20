package expenses

import (
	"cmp"
	"io/fs"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
)

// Get uses the same live, viewer-specific projection as a write conflict.
func Get(v *changes.View, id string) (core.Data, error) {
	r, ok := v.Get("expense", id)
	if !ok {
		return nil, &core.Error{Code: core.NotFound}
	}
	return render(v, r)
}

func render(v *changes.View, row core.Record) (core.Data, error) {
	d := v.Render(row)
	if d == nil {
		return nil, diagnostic.At("expenses", "read expense", fs.ErrInvalid)
	}
	return d, nil
}

// List computes store totals across all visible rows before applying any
// filter or cursor. An item outside the page can still meet the threshold.
func List(v *changes.View, filter core.Data) ([]core.Data, error) {
	if err := checkFilter(filter); err != nil {
		return nil, err
	}
	rows := v.List("expense")
	p := newProjection(v, rows)
	slices.SortFunc(rows, func(a, b core.Record) int {
		return cmp.Or(cmp.Compare(b.Data.String("date"), a.Data.String("date")),
			b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	out := make([]core.Data, 0, len(rows))
	for _, row := range rows {
		if matches(row.Data, filter) {
			d := p.expense(row)
			if d == nil {
				return nil, diagnostic.At("expenses", "read expense", fs.ErrInvalid)
			}
			out = append(out, d)
		}
	}
	return out, nil
}

func checkFilter(filter core.Data) error {
	if len(filter) != 0 && !fields.Only(filter, "date", "category", "member_id", "item_id", "tax_refund") {
		return core.Invalid("query")
	}
	if _, ok := filter["date"]; ok && !date(filter.String("date")) {
		return core.Invalid("date")
	}
	if _, ok := filter["category"]; ok && !category(filter.String("category")) {
		return core.Invalid("category")
	}
	for _, key := range []string{"member_id", "item_id"} {
		if _, ok := filter[key]; ok && !core.ValidID(filter.String(key)) {
			return core.Invalid(key)
		}
	}
	if _, ok := filter["tax_refund"]; ok && filter["tax_refund"] != "any" && !refundStatus(filter.String("tax_refund")) {
		return core.Invalid("tax_refund")
	}
	return nil
}

func matches(d, filter core.Data) bool {
	for _, key := range []string{"date", "category", "item_id"} {
		if filter[key] != nil && filter[key] != d[key] {
			return false
		}
	}
	if member := filter.String("member_id"); member != "" && !includes(people(d, "payers"), member) && !includes(people(d, "parts"), member) {
		return false
	}
	want := filter.String("tax_refund")
	status := core.Object(d["tax_refund"]).String("status")
	return want == "" || want == status || want == "any" && status != ""
}

var japan = rules.Japan().TaxRefund

type storeDay struct{ passport, store, date string }

func keyFor(tr core.Data) storeDay {
	return storeDay{tr.String("passport_member_id"), tr.String("store"), tr.String("purchase_date")}
}

type projection struct {
	view   *changes.View
	settle string
	rates  calc.Rates
	totals map[storeDay]int64
}

func newProjection(v *changes.View, rows []core.Record) projection {
	p := projection{view: v, settle: v.Book().Data.String("settle_currency"), rates: model.Rates(v), totals: map[storeDay]int64{}}
	for _, r := range rows {
		tr := core.Object(r.Data["tax_refund"])
		if tr == nil || tr.String("status") == "failed" || personal(r.Data) != (r.PrivateTo != "") {
			continue
		}
		included := model.Money(tr["tax_included"])
		if included.Currency != japan.Threshold.Currency {
			continue
		}
		key := keyFor(tr)
		// Totals above the threshold are never displayed. Stop early to
		// bound the sum even for many maximum-size amounts.
		if p.totals[key] < japan.Threshold.Amount {
			if n := calc.TaxExcluded(included, tr.String("tax_rate")); n != nil {
				p.totals[key] += n.Amount
			}
		}
	}
	return p
}

func project(v *changes.View, r core.Record) core.Data {
	var rows []core.Record
	tr := core.Object(r.Data["tax_refund"])
	if tr.String("status") == "pending_customs" && core.Object(tr["tax_included"]).String("currency") == japan.Threshold.Currency {
		rows = v.List("expense")
	}
	return newProjection(v, rows).expense(r)
}

func (p projection) expense(r core.Record) core.Data {
	if personal(r.Data) != (r.PrivateTo != "") || validate(r.Data) != nil {
		return nil
	}
	public := core.Data{}
	for _, key := range editable {
		public[key] = r.Data[key]
	}
	r.Data = public
	d := r.Public()
	d["effective"] = nil
	attachments.Include(p.view, "expense", r.ID, d)
	if cost, err := calc.Effective(model.Expense(d), p.settle, p.rates); err == nil && cost != nil {
		d["effective"] = money(*cost)
	}
	if tr := core.Object(d["tax_refund"]); tr != nil {
		tr["hints"] = p.hints(tr, d.String("category"))
	}
	return d
}

func money(m calc.Money) core.Data {
	return core.Data{"amount": m.Amount, "currency": m.Currency}
}

func (p projection) hints(tr core.Data, category string) []any {
	hints := []any{}
	if tr.String("status") != "pending_customs" {
		return hints
	}
	t := japan.Threshold
	total := p.totals[keyFor(tr)]
	if core.Object(tr["tax_included"]).String("currency") == t.Currency && total < t.Amount {
		hints = append(hints, core.Data{
			"kind":            "below_threshold",
			"store_day_total": money(calc.Money{Amount: total, Currency: t.Currency}),
			"shortfall":       money(calc.Money{Amount: t.Amount - total, Currency: t.Currency}),
		})
	}
	purchase, _ := time.Parse(time.DateOnly, tr.String("purchase_date"))
	leave := purchase.AddDate(0, 0, japan.LeaveWithinDays).Format(time.DateOnly)
	hints = append(hints, core.Data{"kind": "leave_by", "date": leave})
	if category == "food" {
		hints = append(hints, core.Data{"kind": "consumable"})
	}
	return hints
}
