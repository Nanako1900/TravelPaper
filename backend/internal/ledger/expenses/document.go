package expenses

import (
	"math"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

var editable = []string{
	"date", "description", "category", "amount", "charged", "payers",
	"split", "item_id", "booking_id", "tax_refund",
}

func document(v *changes.View, current *core.Record, input core.Data) (core.Data, error) {
	if !fields.Only(input, editable...) || current != nil && len(input) == 0 {
		return nil, core.Invalid("body")
	}
	if err := nonemptyObjects(input); err != nil {
		return nil, err
	}
	var old core.Data
	if current != nil {
		old = current.Data
	} else {
		zone, err := time.LoadLocation(v.Book().Data.String("timezone"))
		if err != nil {
			return nil, diagnostic.At("expenses", "load timezone", err)
		}
		old = core.Data{
			"date": v.Now.In(zone).Format(time.DateOnly), "category": "other",
			"description": nil, "charged": nil, "item_id": nil, "booking_id": nil, "tax_refund": nil,
		}
		if _, supplied := input["split"]; !supplied {
			old["split"] = core.Data{"mode": "equal", "parts": []any{}}
		}
	}
	d := fields.Merge(old, input)
	completePeople(v, d, input, current == nil)
	if old["tax_refund"] == nil {
		completeRefund(core.Object(d["tax_refund"]))
	}
	if err := checkWrite(v, current, d); err != nil {
		return nil, err
	}
	return d, nil
}

func nonemptyObjects(input core.Data) error {
	for _, key := range []string{"amount", "charged", "split", "tax_refund"} {
		if input[key] != nil && len(core.Object(input[key])) == 0 {
			return core.Invalid(key)
		}
	}
	tr := core.Object(input["tax_refund"])
	for _, key := range []string{"tax_included", "estimated_refund", "refunded"} {
		if tr[key] != nil && len(core.Object(tr[key])) == 0 {
			return core.Invalid("tax_refund")
		}
	}
	return nil
}

func array(value any) []any { return fields.Array[core.Data](value, math.MaxInt) }

func completePeople(v *changes.View, d, input core.Data, creating bool) {
	payers := array(d["payers"])
	if _, supplied := input["payers"]; !supplied && (creating || input["amount"] != nil && len(payers) == 1) {
		id := v.Actor.MemberID
		if !creating {
			id = core.Object(payers[0]).String("member_id")
		}
		payers = []any{core.Data{"member_id": id, "amount": core.Object(d["amount"])["amount"]}}
	}
	d["payers"] = payers
	split := core.Object(d["split"])
	parts := array(split["parts"])
	if parts == nil {
		return
	}
	// Freeze the allocation when saving. Later arrivals do not owe a share.
	if len(parts) == 0 {
		switch split.String("mode") {
		case "equal":
			for _, id := range model.Active(model.Members(v)) {
				parts = append(parts, core.Data{"member_id": id})
			}
		case "personal":
			parts = []any{core.Data{"member_id": v.Actor.MemberID}}
		}
	}
	split["parts"] = parts
}

func completeRefund(next core.Data) {
	if next == nil {
		return
	}
	for _, key := range []string{"refunded", "refund_method"} {
		if _, ok := next[key]; !ok {
			next[key] = nil
		}
	}
	if _, ok := next["estimated_refund"]; ok {
		return
	}
	next["estimated_refund"] = nil
	if fields.Money(next["tax_included"]) && validRate(next.String("tax_rate")) {
		estimate := calc.EstimateRefund(model.Money(next["tax_included"]), next.String("tax_rate"))
		next["estimated_refund"] = money(*estimate)
	}
}
