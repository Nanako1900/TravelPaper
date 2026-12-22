//go:build integration

package contract_test

import (
	"fmt"
	"testing"
	"time"
)

func TestCurrentBookingAttentionAndCancellationFollowAssignment(t *testing.T) {
	s, a, id := openTrip(t)
	b, _ := itineraryPeer(t, s, a, id)
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	in := fmt.Sprintf(`{"title":"雾川","due_date":%q,"free_cancel_until":%q}`, tomorrow, tomorrow)
	saved := s.call(t, a, "createBooking", id, in, 201)
	booking := textField(t, saved.body, "id")
	path := id + "/" + booking
	alerts := func(who browser, want int) []object {
		t.Helper()
		return rowsOf(t, s.call(t, who, "listAttention", "", "", 200).body, "items", want)
	}
	want := object{"kind": "booking_due", "target": object{"book_id": id, "type": "booking", "id": booking}, "date": tomorrow, "subject": "雾川", "actor_member_id": nil}
	wantFields(t, alerts(a, 1)[0], want)
	wantFields(t, alerts(b, 1)[0], want)
	s.call(t, b, "claimBooking", path, "", 200, "If-Match", `"1"`)
	alerts(a, 0)
	wantFields(t, alerts(b, 1)[0], want)
	s.call(t, b, "markBookingBooked", path, "", 200, "If-Match", `"2"`)
	want["kind"] = "free_cancel_due"
	alerts(a, 0)
	wantFields(t, alerts(b, 1)[0], want)
	s.call(t, b, "patchBooking", path, `{"status":"dropped"}`, 200, "If-Match", `"3"`)
	alerts(b, 0)
}
