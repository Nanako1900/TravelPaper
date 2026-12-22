package web

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func checkAttention(t *testing.T, f *testkit.Fixture, viewer core.Actor, want ...core.Data) {
	t.Helper()
	var got []core.Data
	err := f.Engine.ReadHistory(t.Context(), viewer, f.BookID, func(v *changes.View) error {
		rows, err := attentionFor(v)
		got = rows
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	byKey := func(a, b core.Data) int { return strings.Compare(alertKey(a), alertKey(b)) }
	slices.SortFunc(got, byKey)
	want = slices.Clone(want)
	slices.SortFunc(want, byKey)
	if len(got) != len(want) || len(want) != 0 && !reflect.DeepEqual(got, want) {
		t.Errorf("member %s got %v, want %v", viewer.MemberID, got, want)
	}
}

func attentionPeer(f *testkit.Fixture) core.Actor {
	user := core.NewID()
	m := f.Seed("member", "", core.Data{"status": "active", "_user_id": user})
	return core.Actor{Via: core.Web, UserID: user, MemberID: m.ID}
}

func TestAttentionRoutesBookingAndTransferByCurrentMembership(t *testing.T) {
	f := testkit.New()
	// The Jan 1 10:00 Tokyo opening (01:00 UTC) is Dec 31 in this book.
	f.Now = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	const date = "2026-12-31"
	f.Seed("book", f.BookID, core.Data{"timezone": "America/Los_Angeles", "end_date": "2027-02-01"})
	peer, recipient := attentionPeer(f), attentionPeer(f)
	item := f.Seed("item", "", core.Data{"type": "transport", "date": "2027-02-01", "title": "雾川",
		"transport": core.Data{"booking_rule": "jp.ekinet"}})
	due := f.Seed("booking", "", core.Data{"status": "todo", "title": "星原", "due_date": date,
		"assignee_member_id": recipient.MemberID, "item_id": item.ID})
	free := f.Seed("booking", "", core.Data{"status": "booked", "title": "星原", "free_cancel_until": date,
		"assignee_member_id": recipient.MemberID})
	// A proxy marked this transfer. The trigger stays the proxy even
	// when the recipient later leaves and the alert goes to everyone.
	payer := f.Seed("member", "", core.Data{"status": "left", "_user_id": core.NewID()})
	sent := f.Seed("transfer", "", core.Data{"status": "sent", "from_member_id": payer.ID, "to_member_id": recipient.MemberID})
	v := &changes.View{BookID: f.BookID}
	booking := alert(v, "booking_due", "booking", due.ID, "星原", date, nil)
	booking["overdue"] = false
	want := []core.Data{
		booking, alert(v, "free_cancel_due", "booking", free.ID, "星原", date, nil),
		alert(v, "sale_opens", "item", item.ID, "雾川", date, nil),
		alert(v, "transfer_to_confirm", "transfer", sent.ID, nil, nil, f.Actor.MemberID),
	}
	checkAttention(t, f, recipient, want...)
	checkAttention(t, f, f.Actor)
	checkAttention(t, f, peer)
	for _, row := range want {
		row["assignee_member_id"] = recipient.MemberID
	}
	for _, tc := range []struct {
		name, status string
		account      any
	}{
		{"unclaimed", "active", nil}, {"left", "left", recipient.UserID}, {"removed", "removed", recipient.UserID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.Seed("member", recipient.MemberID, core.Data{"status": tc.status, "_user_id": tc.account})
			checkAttention(t, f, f.Actor, want...)
			checkAttention(t, f, peer, want...)
		})
	}
}

func TestLocalTripEndStopsItineraryOnlyAndArchiveStopsApprovals(t *testing.T) {
	f := testkit.New()
	peer, target := attentionPeer(f), attentionPeer(f)
	pending := core.Data{"requested_by_member_id": peer.MemberID}
	book := f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "timezone": "Asia/Tokyo", "end_date": "2026-12-31", "pending_deletion": pending})
	f.Seed("member", target.MemberID, core.Data{"name": "星原", "status": "active", "_user_id": target.UserID, "pending_removal": pending})
	booking := f.Seed("booking", "", core.Data{"title": "星原", "status": "todo", "due_date": "2026-12-01", "assignee_member_id": f.Actor.MemberID})
	cancel := f.Seed("booking", "", core.Data{"title": "星原", "status": "booked", "free_cancel_until": "2027-01-01", "assignee_member_id": f.Actor.MemberID})
	transfer := f.Seed("transfer", "", core.Data{"status": "sent", "from_member_id": peer.MemberID, "to_member_id": f.Actor.MemberID})
	transfer.By = peer.MemberID
	f.Image.Records[transfer.Key] = transfer
	v := &changes.View{BookID: f.BookID}
	keep := []core.Data{
		alert(v, "approval_needed", "book", book.ID, "示例之旅", nil, peer.MemberID),
		alert(v, "approval_needed", "member", target.MemberID, "星原", nil, peer.MemberID),
		alert(v, "transfer_to_confirm", "transfer", transfer.ID, nil, nil, peer.MemberID),
	}
	due := alert(v, "booking_due", "booking", booking.ID, "星原", "2026-12-01", nil)
	due["overdue"] = true
	free := alert(v, "free_cancel_due", "booking", cancel.ID, "星原", "2027-01-01", nil)
	midnight := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	f.Now = midnight.Add(-time.Microsecond)
	checkAttention(t, f, f.Actor, append(keep, due, free)...)
	f.Now = midnight
	checkAttention(t, f, f.Actor, keep...)
	book.Data["archived"] = true
	f.Image.Records[book.Key] = book
	checkAttention(t, f, f.Actor)
}

func TestTransferReceivedOnlyForPayerDuringSevenDaysFromRecipientConfirmation(t *testing.T) {
	f := testkit.New()
	book := f.Seed("book", f.BookID, core.Data{"timezone": "America/New_York", "end_date": "2026-10-18"})
	recipient, peer := attentionPeer(f), attentionPeer(f)
	confirmed := time.Date(2026, 10, 30, 15, 0, 0, 0, time.UTC)
	r := f.Seed("transfer", "", core.Data{"status": "confirmed", "from_member_id": f.Actor.MemberID, "to_member_id": recipient.MemberID})
	r.By, r.CreatedAt, r.UpdatedAt = recipient.MemberID, confirmed, confirmed
	f.Image.Records[r.Key] = r
	receipt := core.Data{
		"kind": "transfer_received", "target": core.Data{"book_id": f.BookID, "type": "transfer", "id": r.ID},
		"subject": nil, "date": nil, "actor_member_id": recipient.MemberID,
	}
	f.Now = confirmed
	checkAttention(t, f, f.Actor, receipt)
	checkAttention(t, f, recipient)
	checkAttention(t, f, peer)
	// A two-step transfer can have been marked sent long before receipt.
	r.Version, r.CreatedAt = 2, confirmed.AddDate(0, 0, -10)
	f.Image.Records[r.Key] = r
	f.Now = confirmed.Add(7*24*time.Hour - time.Microsecond)
	checkAttention(t, f, f.Actor, receipt)
	f.Now = f.Now.Add(time.Microsecond)
	checkAttention(t, f, f.Actor)
	f.Now = confirmed.Add(-time.Microsecond)
	checkAttention(t, f, f.Actor)
	f.Now = confirmed
	for _, by := range []string{f.Actor.MemberID, peer.MemberID} {
		r.By = by
		f.Image.Records[r.Key] = r
		checkAttention(t, f, f.Actor)
	}
	r.By, r.Version, r.CreatedAt = recipient.MemberID, 1, confirmed
	f.Image.Records[r.Key] = r
	book.Data["archived"] = true
	f.Image.Records[book.Key] = book
	checkAttention(t, f, f.Actor)
	book.Data["archived"] = false
	f.Image.Records[book.Key] = book
	r.DeletedAt = &confirmed
	f.Image.Records[r.Key] = r
	checkAttention(t, f, f.Actor)
}
