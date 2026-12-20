package bookings

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
)

func TestBookingPaymentUsesCallerAndSharesOneUndoableGroup(t *testing.T) {
	f := fixture()
	expenses.Register(f.Engine)
	f.Seed("book", f.BookID, core.Data{"timezone": "Asia/Tokyo", "settle_currency": "CNY"})
	peer := companion(f)
	item := f.Seed("item", "", core.Data{"title": "星原", "type": "stay"})
	deposit := core.Data{"amount": 1450, "currency": "JPY"}
	booking := save(t, f, core.Data{"title": "雾川", "item_id": item.ID, "assignee_member_id": peer.Actor.MemberID, "paid": deposit})
	cmd := editCommand("markBookingBooked", booking, core.Data{"record_expense": true})
	res := run(t, f, f.Request(), cmd, 200)
	d := core.Object(res.Body)
	expenseID := d.String("expense_id")
	if !core.ValidID(expenseID) || d.String("status") != "booked" || d.String("assignee_member_id") != peer.Actor.MemberID || len(f.Delta.Ops) != 2 {
		t.Fatal(d)
	}
	row := f.Image.Records[core.Key{Kind: "expense", ID: expenseID}]
	payers, _ := row.Data["payers"].([]any)
	parts, _ := core.Object(row.Data["split"])["parts"].([]any)
	if row.BookID != f.BookID || row.PrivateTo != "" || row.Data.String("booking_id") != booking.ID || row.Data.String("item_id") != item.ID || row.Data.String("description") != "雾川" || row.Data.String("category") != "stay" ||
		!reflect.DeepEqual(row.Data["amount"], core.Clone[any](deposit)) || len(payers) != 1 || core.Object(payers[0]).String("member_id") != f.Actor.MemberID || len(parts) != 2 {
		t.Fatal(row)
	}
	updated := f.Image.Records[booking.Key]
	if updated.Version != 2 || updated.Data["expense_id"] != nil || updated.Data["record_expense"] != nil || len(f.Image.Groups[res.GroupID].Ops) != 2 {
		t.Fatal(updated)
	}
	reject(t, f, f.Request(), editCommand("markBookingBooked", updated, cmd.Input), core.RuleViolation, "already_exists")
	inverse := run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: res.GroupID}, 200)
	if r := f.Image.Records[booking.Key]; r.Version != 3 || r.Data.String("status") != "todo" || f.Image.Records[row.Key].DeletedAt == nil || len(f.Image.Trash) != 1 {
		t.Fatal(r)
	}
	run(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: inverse.GroupID}, 200)
	if r := f.Image.Records[booking.Key]; r.Version != 4 || r.Data.String("status") != "booked" || f.Image.Records[row.Key].DeletedAt != nil || len(f.Image.Trash) != 0 {
		t.Fatal(r)
	}
}

func TestBookingPaymentRejectsZeroAndDefaultsStandaloneCategory(t *testing.T) {
	f := fixture()
	expenses.Register(f.Engine)
	f.Seed("book", f.BookID, core.Data{"timezone": "Asia/Tokyo", "settle_currency": "CNY"})
	booking := save(t, f, core.Data{"title": "星原"})
	cmd := editCommand("markBookingBooked", booking, core.Data{"record_expense": true, "paid": core.Data{"amount": 0, "currency": "CNY"}})
	reject(t, f, f.Request(), cmd, core.RuleViolation, "booking_payment_required")
	core.Object(cmd.Input["paid"])["amount"] = 1
	result := run(t, f, f.Request(), cmd, 200)
	entry := f.Image.Records[core.Key{Kind: "expense", ID: core.Object(result.Body).String("expense_id")}]
	if entry.Data.String("category") != "other" || entry.Data["item_id"] != nil || entry.Data.String("booking_id") != booking.ID {
		t.Fatal(entry)
	}
}
