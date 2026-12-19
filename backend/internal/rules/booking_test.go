package rules

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestJapanBookingRules(t *testing.T) {
	sale := Opening{MonthsBefore: 1, MissingDay: "first_of_next_month", Time: "10:00"}
	want := []BookingRule{
		{
			Key: "jp.ekinet", Name: "えきねっと", URL: "https://www.eki-net.com/",
			TimeZone: "Asia/Tokyo", VerifiedAt: "2026-12-19", Sale: sale,
			Advance: AdvanceBooking{
				Opening: Opening{MonthsBefore: 1, MissingDay: "first_of_next_month", Time: "14:00"},
				Kind:    "application", Scope: "eligible_jr_reserved_seats_web", DaysBefore: 7,
				ClosesAt: "09:54", ResultsFrom: "10:00",
			},
			Sources: []string{
				"https://www.eki-net.com/top/jrticket/guide/reserve/timein.html",
				"https://www.eki-net.com/top/jrticket/guide/jizen/index.html",
			},
		},
		{
			Key: "jp.smartex", Name: "smartEX", URL: "https://smart-ex.jp/",
			TimeZone: "Asia/Tokyo", VerifiedAt: "2026-12-19", Sale: sale,
			Advance: AdvanceBooking{
				Opening: Opening{MonthsBefore: 12, MissingDay: "first_of_next_month", Time: "05:30"},
				Kind:    "reservation", Scope: "eligible_smartex_service_seats", DaysBefore: 0,
				ClosesAt: "07:30", ResultsFrom: "08:00",
			},
			Sources: []string{
				"https://smart-ex.jp/reservation/useful/accept_time/",
				"https://smart-ex.jp/reservation/useful/pre_time/",
				"https://www.jrkyushu-kippu.jp/fare/ticket/322",
			},
		},
	}
	got := Japan().Booking
	if len(got) != len(want) {
		t.Fatalf("booking rule count = %d, want %d", len(got), len(want))
	}
	for i, rule := range want {
		if !reflect.DeepEqual(got[i], rule) {
			t.Errorf("%s got %+v, want %+v", rule.Key, got[i], rule)
		}
	}
}

func TestJapanBookingWireAndFreshCopies(t *testing.T) {
	rules := Japan()
	if len(rules.Booking) != 2 || len(rules.Booking[1].Sources) == 0 {
		t.Fatalf("missing booking data: %+v", rules.Booking)
	}
	rules.Booking[0].Advance.Time = ""
	rules.Booking[1].Sources[0] = ""
	wire, err := json.Marshal(Japan())
	if err != nil {
		t.Fatal(err)
	}
	var got, want map[string]any
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(japan, &want); err != nil {
		t.Fatal(err)
	}
	// Zero-valued fields such as smartEX's days_before must survive the
	// round trip from the published source through Country to the API.
	if !reflect.DeepEqual(got["booking"], want["booking"]) {
		t.Errorf("booking JSON differs from published source: %s", wire)
	}
}

func TestSaleOpenings(t *testing.T) {
	// Compare calendar dates explicitly across holidays, shorter months,
	// leap days and a non-leap century. The first row is JR East's example.
	for _, tc := range []struct{ ride, ekinet, smartex, regular string }{
		{"2027-08-13", "2027-07-06", "2026-08-13", "2027-07-13"},
		{"2027-01-01", "2026-11-24", "2026-01-01", "2026-12-01"},
		{"2027-02-01", "2026-12-25", "2026-02-01", "2027-01-01"},
		{"2027-03-29", "2027-02-22", "2026-03-29", "2027-03-01"},
		{"2027-03-30", "2027-02-22", "2026-03-30", "2027-03-01"},
		{"2027-03-31", "2027-02-22", "2026-03-31", "2027-03-01"},
		{"2027-05-31", "2027-04-24", "2026-05-31", "2027-05-01"},
		{"2027-07-31", "2027-06-24", "2026-07-31", "2027-07-01"},
		{"2027-10-31", "2027-09-24", "2026-10-31", "2027-10-01"},
		{"2027-12-31", "2027-11-24", "2026-12-31", "2027-12-01"},
		{"2028-02-29", "2028-01-22", "2027-03-01", "2028-01-29"},
		{"2028-03-29", "2028-02-22", "2027-03-29", "2028-02-29"},
		{"2028-03-31", "2028-02-23", "2027-03-31", "2028-03-01"},
		{"2028-08-31", "2028-07-24", "2027-08-31", "2028-07-31"},
		{"2100-03-29", "2100-02-22", "2099-03-29", "2100-03-01"},
	} {
		t.Run(tc.ride, func(t *testing.T) {
			regular := tc.regular + "T10:00:00+09:00"
			wantOpenings(t, "jp.ekinet", tc.ride, tc.ekinet+"T14:00:00+09:00", regular)
			wantOpenings(t, "jp.smartex", tc.ride, tc.smartex+"T05:30:00+09:00", regular)
		})
	}
}

func wantOpenings(t *testing.T, key, date string, want ...string) {
	t.Helper()
	got := SaleOpenings(key, date)
	if len(got) != len(want) {
		t.Fatalf("%s %s openings = %v, want %v", key, date, got, want)
	}
	for i, at := range got {
		if at.Location().String() != "Asia/Tokyo" || at.Format(time.RFC3339Nano) != want[i] {
			t.Errorf("%s %s opening %d = %s (%s), want %s in Asia/Tokyo", key, date, i, at, at.Location(), want[i])
		}
	}
}

func TestSaleOpeningsUnknownKeyOrInvalidDate(t *testing.T) {
	for _, key := range []string{"", "jp", "ekinet", "jp.unknown", "jp.smartEX", "jp.smartex "} {
		if got := SaleOpenings(key, "2028-02-29"); got != nil {
			t.Errorf("unknown key %q returned %v", key, got)
		}
	}
	for _, date := range []string{"", "2027-02-29", "2028-04-31", "2028-3-01", "2028-03-1", "2028-03-01T00:00:00Z", " 2028-03-01"} {
		if got := SaleOpenings("jp.ekinet", date); got != nil {
			t.Errorf("invalid date %q returned %v", date, got)
		}
	}
}
