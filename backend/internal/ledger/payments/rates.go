package payments

import (
	"cmp"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

var decimalRate = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,12})?$`)

func validRate(rate string) bool {
	return decimalRate.MatchString(rate) && strings.Trim(rate, "0.") != ""
}

func projectRate(_ *changes.View, r core.Record) core.Data {
	return core.Clone(core.Data{
		"currency": r.Data.String("currency"), "rate": r.Data.String("rate"),
		"version": r.Version, "updated_by_member_id": r.By, "updated_at": r.UpdatedAt,
	})
}

func setRate(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	currency := cmd.Target
	settle := ed.Book().Data.String("settle_currency")
	if !fields.Currency(currency) || currency == settle {
		return changes.Result{}, core.Invalid("currency")
	}
	current, exists := ed.Get("rate", ed.RateID(currency))
	if exists {
		// An omitted version is a create attempt. Another writer may
		// have published the first agreement since the rates were read.
		if cmd.Version == nil {
			return changes.Result{}, ed.Conflict(current)
		}
		if _, err := ed.Check("rate", current.ID, cmd.Version); err != nil {
			return changes.Result{}, err
		}
	} else if cmd.Version != nil {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	if !fields.Only(cmd.Input, "rate") {
		return changes.Result{}, core.Invalid("body")
	}
	rate := cmd.Input.String("rate")
	if !validRate(rate) {
		return changes.Result{}, core.Invalid("rate")
	}
	if err := checkConversions(ed.View, currency, rate, settle); err != nil {
		return changes.Result{}, err
	}
	data := core.Data{"currency": currency, "rate": rate, "_settle_currency": settle}
	var next core.Record
	var err error
	status := 200
	if exists {
		next, err = ed.Update(current, cmd.Version, data)
	} else {
		status = 201
		next, err = ed.CreateRate(currency, data)
	}
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: status, Body: ed.Render(next)}, nil
}

// Reject unsafe shared amounts. A book-wide agreement must never depend on
// the presence, ownership or amount of anyone's private purchases.
func checkConversions(v *changes.View, currency, rate, settle string) error {
	rates := model.Rates(v)
	rates[currency] = rate
	for _, row := range v.List("expense") {
		if row.PrivateTo != "" {
			continue
		}
		e := model.Expense(row.Data)
		if _, err := calc.Effective(e, settle, rates); err != nil {
			return err
		}
		if _, err := calc.PendingRefund(e, settle, rates); err != nil {
			return err
		}
	}
	return nil
}

// Reject an old proposal even if a concurrent agreement has since been
// retracted. Its currency still owns an ID and a monotonically increasing
// version. The original settlement unit also has to match the book today.
func guardRate(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	d := after.Data
	currency, rate := d.String("currency"), d.String("rate")
	if !shared(v, before, after) || !fields.Only(d, "currency", "rate", "_settle_currency") ||
		!fields.Currency(currency) || !validRate(rate) || before != nil && before.Data.String("currency") != currency {
		return forbidden
	}
	if after.DeletedAt != nil {
		if before == nil || before.DeletedAt != nil || !reflect.DeepEqual(before.Data, d) {
			return forbidden
		}
		return nil
	}
	settle := v.Book().Data.String("settle_currency")
	if currency == settle || d.String("_settle_currency") != settle {
		return forbidden
	}
	if id := v.RateID(currency); id != "" && id != after.ID {
		return core.Rule("already_exists")
	}
	return checkConversions(v, currency, rate, settle)
}

// Rates lists agreed rates and the foreign units required by this viewer's
// live expenses. A charge replaces only the purchase conversion. A pending or
// received refund can still require its own exchange rate.
func Rates(v *changes.View) (core.Data, error) {
	settle := v.Book().Data.String("settle_currency")
	rates := []core.Data{}
	known := map[string]bool{settle: true}
	for _, row := range v.List("rate") {
		rates = append(rates, v.Render(row))
		known[row.Data.String("currency")] = true
	}
	slices.SortFunc(rates, func(a, b core.Data) int {
		return cmp.Compare(a.String("currency"), b.String("currency"))
	})
	missing := []string{}
	require := func(currency string) {
		if !known[currency] {
			missing = append(missing, currency)
			known[currency] = true
		}
	}
	for _, row := range v.List("expense") {
		e := model.Expense(row.Data)
		if e.Charged == nil || e.Charged.Currency != settle {
			require(e.Amount.Currency)
		}
		if tr := e.TaxRefund; tr != nil {
			switch tr.Status {
			case "pending_customs", "customs_confirmed":
				require(tr.EstimatedRefund.Currency)
			case "refunded":
				if tr.Refunded != nil {
					require(tr.Refunded.Currency)
				}
			}
		}
	}
	slices.Sort(missing)
	return core.Data{"settle_currency": settle, "rates": rates, "missing": missing}, nil
}
