package expenses

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

func category(s string) bool {
	return slices.Contains([]string{"transport", "stay", "food", "sight", "shop", "other"}, s)
}

// PostgreSQL calendar dates have no year zero.
func date(s string) bool {
	return fields.Date(s) && !strings.HasPrefix(s, "0000-")
}

func personal(d core.Data) bool { return core.Object(d["split"]).String("mode") == "personal" }

// validate checks the complete, merged document without consulting today's
// membership, links or exchange rates. It also protects read projections.
func validate(d core.Data) error {
	switch {
	case !date(d.String("date")):
		return core.Invalid("date")
	case d["description"] != nil && !fields.String(d["description"], 200):
		return core.Invalid("description")
	case !category(d.String("category")):
		return core.Invalid("category")
	case d["item_id"] != nil && !core.ValidID(d.String("item_id")):
		return core.Invalid("item_id")
	case d["booking_id"] != nil && !core.ValidID(d.String("booking_id")):
		return core.Invalid("booking_id")
	}
	if err := checkMoney(d["amount"], "amount", true); err != nil {
		return err
	}
	if d["charged"] != nil {
		if err := checkMoney(d["charged"], "charged", true); err != nil {
			return err
		}
	}
	total := model.Money(d["amount"])
	if err := checkPeople(array(d["payers"]), "payers", "exact", total.Amount); err != nil {
		return err
	}
	split := core.Object(d["split"])
	if !fields.Only(split, "mode", "parts") {
		return core.Invalid("split")
	}
	if err := checkPeople(array(split["parts"]), "split", split.String("mode"), total.Amount); err != nil {
		return err
	}
	if d["tax_refund"] != nil {
		return checkRefund(core.Object(d["tax_refund"]), total.Currency)
	}
	return nil
}

func checkMoney(value any, key string, positive bool) error {
	d := core.Object(value)
	if !fields.Only(d, "amount", "currency") || !fields.Currency(d.String("currency")) {
		return core.Invalid(key)
	}
	_, err := amountValue(d["amount"], key, positive)
	return err
}

func amountValue(value any, key string, positive bool) (int64, error) {
	n, ok := core.Int64(value)
	if !ok {
		if text, number := value.(json.Number); number {
			if _, err := text.Int64(); errors.Is(err, strconv.ErrRange) {
				return 0, core.Rule("amount_out_of_range")
			}
		}
		return 0, core.Invalid(key)
	}
	if n < 0 || positive && n == 0 {
		return 0, core.Invalid(key)
	}
	if n > fields.MaxAmount {
		return 0, core.Rule("amount_out_of_range")
	}
	return n, nil
}

func checkPeople(people []any, key, mode string, total int64) error {
	limit := 12
	if key == "payers" {
		limit = 2
	}
	if len(people) == 0 || len(people) > limit {
		return core.Invalid(key)
	}
	seen := map[string]bool{}
	var sum int64 // at most 12 amounts, each <= 2^53 - 1
	for _, raw := range people {
		person := core.Object(raw)
		id := person.String("member_id")
		if !core.ValidID(id) || seen[id] {
			return core.Invalid(key)
		}
		seen[id] = true
		switch mode {
		case "equal", "subset", "personal":
			if !fields.Only(person, "member_id") {
				return core.Invalid(key)
			}
		case "shares":
			if !fields.Only(person, "member_id", "shares") || !fields.Integer(person["shares"], 1, 1000000) {
				return core.Invalid(key)
			}
		case "exact":
			if !fields.Only(person, "member_id", "amount") {
				return core.Invalid(key)
			}
			n, err := amountValue(person["amount"], key, true)
			if err != nil {
				return err
			}
			sum += n
		default:
			return core.Invalid(key)
		}
	}
	if mode == "exact" && sum != total {
		return core.Rule(key + "_total")
	}
	return nil
}

func refundStatus(s string) bool {
	return slices.Contains([]string{"pending_customs", "customs_confirmed", "refunded", "failed"}, s)
}

func validRate(s string) bool { return s == "0.10" || s == "0.08" }

var refundFields = []string{
	"status", "passport_member_id", "store", "purchase_date", "tax_rate",
	"tax_included", "estimated_refund", "refunded", "refund_method",
}

func checkRefund(tr core.Data, currency string) error {
	if !fields.Exact(tr, refundFields...) ||
		!refundStatus(tr.String("status")) || !core.ValidID(tr.String("passport_member_id")) ||
		!fields.Text(tr["store"], 120) || !date(tr.String("purchase_date")) || !validRate(tr.String("tax_rate")) ||
		tr["refund_method"] != nil && !fields.String(tr["refund_method"], 200) {
		return core.Invalid("tax_refund")
	}
	purchase, _ := time.Parse(time.DateOnly, tr.String("purchase_date"))
	if tr.String("status") == "pending_customs" && purchase.AddDate(0, 0, japan.LeaveWithinDays).Year() > 9999 {
		return core.Invalid("tax_refund")
	}
	if tr.String("status") == "refunded" && tr["refunded"] == nil {
		return core.Rule("refunded_amount_required")
	}
	if tr.String("status") != "refunded" && tr["refunded"] != nil {
		return core.Invalid("tax_refund")
	}
	for _, field := range []string{"tax_included", "estimated_refund", "refunded"} {
		if field == "refunded" && tr[field] == nil {
			continue
		}
		if err := checkMoney(tr[field], "tax_refund", field == "tax_included"); err != nil {
			return err
		}
		if core.Object(tr[field]).String("currency") != currency {
			return core.Invalid("tax_refund")
		}
	}
	return nil
}
