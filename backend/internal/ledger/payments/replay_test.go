package payments

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestHeldMarksRecheckPayerAndNeverApproveOneStepReceipts(t *testing.T) {
	for _, role := range []string{"from_member_id", "to_member_id"} {
		for _, change := range []string{"unchanged", "claimed", "removed", "left"} {
			t.Run(role+"/"+change, func(t *testing.T) {
				f := example()
				d := f.mark().Input
				d[role], d["status"] = f.guest, "sent"
				if role == "to_member_id" {
					d["status"] = "confirmed"
				}
				id := f.proposeCreate("transfer", d)
				member := f.Image.Records[core.Key{Kind: "member", ID: f.guest}]
				switch change {
				case "claimed":
					member.Data["_user_id"] = core.NewID()
				case "removed", "left":
					member.Data["status"] = change
				}
				// Older proposals might include a one-step confirmation. Even
				// approval in the browser must not commit it as an AI write.
				f.decide(t, id, role == "from_member_id" && change != "claimed")
			})
		}
	}
	for _, change := range []string{"unchanged", "unclaimed", "left", "removed"} {
		f := example()
		actor := f.ai(f.Actor)
		actor.Connection.HoldChanges = true
		held := f.write(t, actor, f.mark(), 202)
		if change != "unchanged" {
			f.depart(f.peer.MemberID, change)
		}
		f.decide(t, held.GroupID, change == "unchanged")
	}
}

func TestHeldMarkCannotForgeReceiptOrUseObsoleteCurrency(t *testing.T) {
	for _, tc := range []struct {
		field string
		value any
	}{
		{"status", "confirmed"}, {"amount", money("JPY", 100)}, {"amount", money("CNY", 0)}, {"extra", nil},
	} {
		f := example()
		d := f.mark().Input
		d["status"] = "sent"
		d[tc.field] = tc.value
		f.decide(t, f.proposeCreate("transfer", d), false)
	}
}

func TestHeldOperationCannotConfirmCancelOrEditAnExistingTransfer(t *testing.T) {
	f := example()
	sent := f.send(t)
	f.decide(t, f.Propose(sent, "amount", money("CNY", 1300)), false)
	del := f.Propose(sent, "status", "sent")
	f.Image.Groups[del].Pending[0].Action = "delete"
	f.decide(t, del, false)

	// Even the recipient's own web approval of a group is not a receipt.
	cmd := f.mark()
	cmd.Input["from_member_id"], cmd.Input["to_member_id"] = f.peer.MemberID, f.Actor.MemberID
	received := f.write(t, f.peer, cmd, 201)
	row := f.Image.Groups[received.GroupID].Ops[0].After
	f.decide(t, f.Propose(row, "status", "confirmed"), false)
}

func rateData() core.Data {
	return core.Data{"currency": "JPY", "rate": "0.05", "_settle_currency": "CNY"}
}

func TestHeldCreationReservesOnlyOneRateIdentityPerCurrency(t *testing.T) {
	for _, intervene := range []string{"none", "create", "create then undo"} {
		t.Run(intervene, func(t *testing.T) {
			f := example()
			id := f.proposeCreate("rate", rateData())
			if intervene != "none" {
				res := f.write(t, f.peer, quote("JPY", "0.0485"), 201)
				if intervene == "create then undo" {
					f.undo(t, f.peer, res.GroupID, true)
				}
			}
			f.decide(t, id, intervene == "none")
		})
	}
}

func TestRateReplayProtectsCurrencyAndRevalidatesFields(t *testing.T) {
	f := example()
	created := f.write(t, f.Actor, quote("JPY", "0.05"), 201)
	r := f.Image.Groups[created.GroupID].Ops[0].After
	for _, tc := range []struct {
		field string
		value any
	}{
		{"currency", "USD"}, {"_settle_currency", "USD"}, {"extra", nil}, {"rate", "0.00"}, {"rate", "1/2"},
	} {
		f.decide(t, f.Propose(r, tc.field, tc.value), false)
	}
	f.decide(t, f.Propose(r, "rate", "0.0485"), true)
	for _, currency := range []string{"CNY", "zzz"} {
		d := rateData()
		d["currency"] = currency
		f.decide(t, f.proposeCreate("rate", d), false)
	}
}

func TestRateUndoNeverRepurposesOldSettlementUnits(t *testing.T) {
	f := example()
	res := f.write(t, f.Actor, quote("JPY", "0.05"), 201)
	deleted := f.undo(t, f.Actor, res.GroupID, true)
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["settle_currency"] = "USD"
	f.undo(t, f.Actor, deleted, false)
	f.expectRates(t, f.peer, "USD", []core.Data{}, []string{})
	updated := f.write(t, f.Actor, quote("JPY", "0.0080"), 201)
	after := f.Image.Groups[updated.GroupID].Ops[0].After
	if after.Data["_settle_currency"] != "USD" || after.Version != 3 {
		t.Fatalf("new agreement must use new settlement units, got %+v", after)
	}
}

func TestRateReplayChecksNewExpensesForOverflow(t *testing.T) {
	f := example()
	created := f.write(t, f.Actor, quote("JPY", "0.02"), 201)
	cmd := quote("JPY", "0.01")
	cmd.Version = &f.Image.Groups[created.GroupID].Ops[0].After.Version
	updated := f.write(t, f.peer, cmd, 200)
	row := f.Image.Groups[updated.GroupID].Ops[0].After
	held := f.Propose(row, "rate", "0.02")
	f.Seed("expense", "", f.purchase("JPY", fields.MaxAmount, false))
	f.decide(t, held, false)
	f.undo(t, f.Actor, updated.GroupID, false)
	f.expectRates(t, f.Actor, "CNY", []core.Data{core.Object(updated.Body)}, []string{})
}

func TestHeldPaymentsRejectPrivateRowsAndEditsDuringDeletion(t *testing.T) {
	f := example()
	d := f.mark().Input
	d["status"] = "sent"
	for _, id := range []string{f.proposeCreate("transfer", d), f.proposeCreate("rate", rateData())} {
		f.Image.Groups[id].Pending[0].After.PrivateTo = f.Actor.UserID
		f.decide(t, id, false)
	}
	res := f.write(t, f.Actor, quote("JPY", "0.05"), 201)
	row := f.Image.Groups[res.GroupID].Ops[0].After
	id := f.Propose(row, "rate", "0.06")
	f.Image.Groups[id].Pending[0].Action = "delete"
	f.decide(t, id, false)
}
