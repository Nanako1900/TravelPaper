package sample

import (
	"context"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func yen(n int) core.Data { return core.Data{"amount": n, "currency": "JPY"} }

// Reproduce the amounts, dates and weights in sampleLedger.ts. The example
// itinerary uses its own item slots and generated entity IDs.
func (x example) ledger(ctx context.Context, peer core.Actor) error {
	he := x
	he.req.Actor = peer
	if _, err := he.write(ctx, changes.Command{Name: "setRate", Target: "JPY", Input: core.Data{"rate": "0.0485"}}); err != nil {
		return err
	}
	for _, entry := range x.purchases() {
		writer := x
		if entry.payer == x.peer {
			writer = he
		}
		if _, err := writer.write(ctx, changes.Command{Name: "createExpense", Input: entry.data}); err != nil {
			return err
		}
	}
	// Exercise a sent transfer and its cancellation in history. The reference
	// ledger starts with no outstanding or confirmed transfer records.
	transfer, err := x.write(ctx, changes.Command{Name: "markTransferSent", Input: core.Data{
		"from_member_id": x.owner, "to_member_id": x.peer, "amount": core.Data{"amount": 114202, "currency": "CNY"},
	}})
	if err != nil {
		return err
	}
	_, err = x.write(ctx, changes.Command{Name: "cancelTransfer", Target: transfer.String("id"), Version: new(int64(1))})
	return err
}

type purchase struct {
	payer string
	data  core.Data
}

func (x example) purchases() []purchase {
	me, he, guest := x.owner, x.peer, x.guest
	out := []purchase{}
	add := func(day, slot int, description, category string, amount int, payer string) core.Data {
		d := core.Data{"date": x.date(day), "description": description, "category": category, "amount": yen(amount), "payers": []core.Data{{"member_id": payer, "amount": amount}}}
		if slot != 0 {
			d["item_id"] = x.items[slot]["id"]
		}
		out = append(out, purchase{payer, d})
		return d
	}
	split := func(mode string, parts ...core.Data) core.Data { return core.Data{"mode": mode, "parts": parts} }
	refund := func(day int, id, store, status string, n int) core.Data {
		return core.Data{"passport_member_id": id, "store": store, "status": status, "purchase_date": x.date(day), "tax_rate": "0.10", "tax_included": yen(n)}
	}
	add(-20, 4, "雾川", "stay", 36000, he)["booking_id"] = x.items[4]["booking_id"]
	add(-12, 5, "雾川", "sight", 4500, he)["booking_id"] = x.items[5]["booking_id"]
	add(-5, 0, "示例之旅", "other", 3000, me)["charged"] = core.Data{"amount": 15230, "currency": "CNY"}
	add(1, 6, "雾川", "food", 3300, me)
	add(0, 2, "雾川", "food", 12600, guest)["split"] = split("subset", core.Data{"member_id": me}, core.Data{"member_id": guest})
	add(1, 8, "雾川", "other", 6000, me)["split"] = split("exact", core.Data{"member_id": me, "amount": 2000}, core.Data{"member_id": he, "amount": 2500}, core.Data{"member_id": guest, "amount": 1500})
	pottery := add(3, 15, "星原", "shop", 16500, he)
	pottery["split"] = split("shares", core.Data{"member_id": me, "shares": 2}, core.Data{"member_id": he, "shares": 1})
	pottery["tax_refund"] = refund(3, he, "星原", "customs_confirmed", 16500)
	small := add(1, 0, "雾川", "shop", 4620, me)
	small["split"] = split("subset", core.Data{"member_id": me}, core.Data{"member_id": guest})
	small["tax_refund"] = refund(1, me, "雾川", "pending_customs", 4620)
	own := add(2, 0, "星原", "shop", 22000, me)
	own["split"] = split("personal", core.Data{"member_id": me})
	own["tax_refund"] = refund(2, me, "星原", "pending_customs", 22000)
	paid := refund(2, he, "星原", "refunded", 11000)
	paid["refunded"] = yen(950)
	add(2, 0, "星原", "shop", 11000, he)["tax_refund"] = paid
	add(4, 0, "星原", "food", 2500, he)["amount"] = core.Data{"amount": 2500, "currency": "USD"}
	return out
}
