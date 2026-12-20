//go:build integration

package contract_test

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

type shareExample struct {
	*sdkVisit
	peerID, train, stay, booking, page string
	common, personal                   string
	cover, external, hotel             sharePhoto
	hiddenFiles, private               []string
}

func fullShareBook(t *testing.T) *shareExample {
	t.Helper()
	f := &shareExample{sdkVisit: visit(t)}
	picture := "https://example.org/sample-avatar"
	sessions := session.New(f.pool, rand.Text()+rand.Text())
	_, err := sessions.Issue(t.Context(), account.Profile{Provider: "dev", Subject: "阿树", Name: "团团", Picture: &picture}, "", "")
	testdb.Require(t, err)
	accountInfo := f.call(t, f.owner, "getMe", "", "", 200).body
	wantFields(t, accountInfo, object{"display_name": "团团", "avatar_url": picture})
	people := rowsOf(t, f.call(t, f.peer, "listMembers", f.book, "", 200).body, "items", 2)
	wantFields(t, people[0], object{"name": "阿树", "avatar_url": picture, "id": f.member, "claimed": true})
	f.peerID = textField(t, people[1], "id")
	f.private = []string{f.book, textField(t, accountInfo, "id"), picture, "团团", f.owner.token, f.peer.token, f.owner.csrf, f.peer.csrf, f.access, f.refresh}
	f.itinerary(t)
	f.ledger(t)
	f.pages(t)
	f.filesAndPhotos(t)
	return f
}

func (f *shareExample) itinerary(t *testing.T) {
	t.Helper()
	f.call(t, f.owner, "patchDay", f.book+"/2026-12-01", `{"city":"雾川","title":"示例之旅"}`, 200, "If-Match", `"0"`)
	input := fmt.Sprintf(`{"date":"2026-12-01","title":"星原","type":"transport","participant_ids":[%q],
        "time":{"kind":"range","start":"09:00","end":"11:00"},"highlight":true,"needs_booking":true,
        "transport":{"from":"雾川","to":"星原","service":"示例之旅","pax":2,"number":"1","depart_time":"09:00","arrive_time":"11:00",
        "seat_class":"sample-class","seats":"sample-seats","pickup":"sample-pickup","reservation_no":"sample-reservation",
        "booking_rule":"sample.ticket","fare":{"amount":2345,"currency":"JPY"}},"estimate":{"min":2345,"max":3456,"currency":"JPY"}}`, f.member)
	train := f.call(t, f.owner, "createItem", f.book, input, 201).body
	f.train, f.booking = textField(t, train, "id"), textField(t, train, "booking_id")
	wantFields(t, obj(t, train["transport"]), object{"reservation_no": "sample-reservation", "seats": "sample-seats"})
	booked := f.call(t, f.owner, "markBookingBooked", f.book+"/"+f.booking, `{"confirmation_no":"sample-booking","paid":{"amount":2345,"currency":"JPY"}}`, 200, "If-Match", `"1"`)
	wantFields(t, booked.body, object{"status": "booked", "confirmation_no": "sample-booking", "item_id": f.train})
	const room = `{"date":"2026-12-01","title":"sample-stay","type":"stay","note":"sample-stay-note",
        "links":[{"label":"星原","url":"https://example.org/sample-stay-link"}],
        "place":{"name":"sample-stay-name","address":"sample-stay-address","maps_url":"https://example.org/sample-stay-map"},
        "stay":{"check_in_date":"2026-12-01","check_out_date":"2026-12-03","check_in_time":"16:00","check_out_time":"10:00",
        "guests":2,"room":"sample-room","confirmation_no":"sample-confirmation"}}`
	stay := f.call(t, f.owner, "createItem", f.book, room, 201).body
	f.stay = textField(t, stay, "id")
	wantFields(t, obj(t, stay["stay"]), object{"confirmation_no": "sample-confirmation", "room": "sample-room"})
	leg := strings.TrimSuffix(itineraryRoute(f.train, f.stay), "}") + `,"minutes":13,"note":"雾川",
        "cost":{"amount":7654,"currency":"JPY"},"cost_per_person":true,"maps_url":"https://example.org/sample-route"}`
	route := f.call(t, f.owner, "upsertLeg", f.book, leg, 201)
	wantFields(t, route.body, object{"maps_url": "https://example.org/sample-route"})
	f.private = append(f.private, f.booking, "sample-reservation", "sample-class", "sample-seats", "sample-pickup", "sample.ticket",
		"sample-room", "sample-confirmation", "sample-booking", "sample-route", textField(t, route.body, "id"))
}

func (f *shareExample) ledger(t *testing.T) {
	t.Helper()
	f.call(t, f.owner, "setRate", f.book+"/JPY", ledgerRate, 201)
	add := func(price int, description string, personal bool) string {
		t.Helper()
		in := object{"date": "2026-12-01", "category": "food", "description": description,
			"amount": object{"amount": price, "currency": "JPY"}, "tax_refund": ledgerRefund(f.member, price)}
		if personal {
			in["split"] = object{"mode": "personal", "parts": []any{}}
		}
		row := f.call(t, f.owner, "createExpense", f.book, ledgerInput(t, in), 201)
		wantFields(t, row.body, object{"description": description})
		return textField(t, row.body, "id")
	}
	f.common = add(2200, "sample-common", false)
	f.personal = add(3300, "sample-personal", true)
	refunded := add(4400, "sample-refunded", false)
	path := f.book + "/" + refunded
	f.call(t, f.owner, "patchExpense", path, `{"tax_refund":{"status":"customs_confirmed"}}`, 200, "If-Match", `"1"`)
	const paid = `{"tax_refund":{"status":"refunded","refunded":{"amount":181,"currency":"JPY"}}}`
	settled := f.call(t, f.owner, "patchExpense", path, paid, 200, "If-Match", `"2"`)
	wantMoney(t, settled.body, "effective", "CNY", 21095)
	wantRefundTotals(t, f.call(t, f.owner, "listTaxRefunds", f.book, "", 200).body, 500, 0, 181)
	wantRefundTotals(t, f.call(t, f.peer, "listTaxRefunds", f.book, "", 200).body, 200, 0, 181)
	wantProblem(t, f.call(t, f.peer, "getExpense", f.book+"/"+f.personal, "", 404), "not_found", nil)
	f.private = append(f.private, f.common, f.personal, refunded, "sample-common", "sample-personal", "sample-refunded")
}

func (f *shareExample) pages(t *testing.T) {
	t.Helper()
	page := f.tool(t, "upsert_page", object{"book_id": f.book, "title": "星原", "body_md": "**雾川**", "pinned_date": "2026-12-01"}, "")
	f.page = textField(t, page, "id")
	group := textField(t, page, "change_set_id")
	f.tool(t, "describe_change", object{"book_id": f.book, "summary": "sample-history"}, "")
	history := f.call(t, f.peer, "getChangeSet", f.book+"/"+group, "", 200)
	wantFields(t, history.body, object{"summary": "sample-history"})
	const original = `{"title":"sample-original-title","body_md":"sample-original-body","kind":"original"}`
	hidden := f.call(t, f.owner, "createPage", f.book, original, 201)
	wantFields(t, hidden.body, object{"kind": "original", "body_md": "sample-original-body"})
	day := f.book + "/2026-12-01"
	f.call(t, f.owner, "writeJournal", day, `{"body_md":"sample-journal-a"}`, 200)
	f.call(t, f.peer, "writeJournal", day, `{"body_md":"sample-journal-b"}`, 200)
	notes := rowsOf(t, f.call(t, f.peer, "listJournals", day, "", 200).body, "entries", 2)
	f.private = append(f.private, group, "sample-history", textField(t, hidden.body, "id"), "sample-original", "sample-journal",
		textField(t, notes[0], "id"), textField(t, notes[1], "id"))
}

func (f *shareExample) filesAndPhotos(t *testing.T) {
	t.Helper()
	for _, tc := range []struct{ kind, id, role, visibility string }{
		{"", "", "inbox", "private"}, {"booking", f.booking, "voucher", "book"}, {"item", f.train, "voucher", "book"},
		{"expense", f.common, "receipt", "book"}, {"expense", f.personal, "receipt", "private"},
	} {
		form := b4PNG(t)
		if tc.kind != "" {
			form.target = b4Target(tc.kind, tc.id)
		}
		file := form.send(t, f.site, f.owner, "uploadAttachment", f.book, 201)
		wantFields(t, file.body, object{"role": tc.role, "visibility": tc.visibility})
		b4VisiblePNG(t, f.site, f.owner, f.book, file.body)
		f.hiddenFiles = append(f.hiddenFiles, textField(t, file.body, "id"))
	}
	f.cover = uploadSharePhoto(t, f.site, f.owner, f.book, "book", f.book, "own", 1)
	f.external = uploadSharePhoto(t, f.site, f.owner, f.book, "day", "2026-12-01", "external", 2)
	f.hotel = uploadSharePhoto(t, f.site, f.owner, f.book, "item", f.stay, "own", 3)
	f.private = append(f.private, f.hiddenFiles...)
	f.private = append(f.private, "雾川.png")
}

func (f *shareExample) publicDays(token string, include object) []any {
	train := object{"id": f.train, "time": object{"kind": "range", "start": "09:00", "end": "11:00"},
		"title": "星原", "type": "transport", "highlight": true, "withheld": false, "note": nil, "photo": nil, "place": nil, "links": []any{}, "stay": nil,
		"transport": object{"from": "雾川", "to": "星原", "service": "示例之旅", "number": "1", "depart_time": "09:00", "arrive_time": "11:00"}}
	stay := object{"id": f.stay, "time": object{"kind": "none"}, "type": "stay", "highlight": false, "withheld": true,
		"title": nil, "note": nil, "photo": nil, "place": nil, "links": []any{}, "transport": nil,
		"stay": object{"check_in_date": "2026-12-01", "check_out_date": "2026-12-03"}}
	if include["stay_names"] == true {
		stay["title"], stay["note"], stay["withheld"], stay["photo"] = "sample-stay", "sample-stay-note", false, f.hotel.public(token)
		stay["place"] = object{"name": "sample-stay-name", "address": "sample-stay-address", "maps_url": "https://example.org/sample-stay-map"}
		stay["links"] = []any{object{"label": "星原", "url": "https://example.org/sample-stay-link"}}
	}
	leg := object{"from_item_id": f.train, "to_item_id": f.stay, "mode": "walk", "minutes": 13.0, "note": "雾川"}
	var days []any
	for i := 1; i <= 5; i++ {
		day := object{"date": fmt.Sprintf("2026-12-%02d", i), "title": nil, "city": nil, "stay_title": nil, "stay_withheld": false,
			"photo": nil, "items": []any{}, "legs": []any{}, "journals": []any{}}
		if i <= 2 {
			day["stay_title"], day["stay_withheld"] = stay["title"], stay["withheld"]
		}
		if i == 1 {
			day["city"], day["title"], day["items"], day["legs"] = "雾川", "示例之旅", []any{train, stay}, []any{leg}
			if include["external_photos"] == true {
				day["photo"] = f.external.public(token)
			}
		}
		days = append(days, day)
	}
	return days
}

func (f *shareExample) expected(token string, include object) object {
	result := object{"title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-05", "timezone": "Asia/Tokyo",
		"local_currency": "JPY", "settle_currency": "CNY", "mode": "live", "final_set_at": nil, "cover_photo": f.cover.public(token),
		"members": []any{object{"id": f.member, "name": "阿树", "color": 0.0}, object{"id": f.peerID, "name": "小禾", "color": 1.0}},
		"pages":   []any{object{"id": f.page, "title": "星原", "body_md": "**雾川**", "pinned_date": "2026-12-01"}},
		"days":    f.publicDays(token, include), "spending": nil, "tax_refunds": nil}
	money := func(amount int, currency string) object {
		return object{"amount": float64(amount), "currency": currency}
	}
	if include["ledger"] == true {
		// (2200 + 4400 - 181) JPY at 0.05 CNY per JPY, rounded down per member.
		result["spending"] = object{"total": money(32095, "CNY"), "per_person": money(16047, "CNY"),
			"by_category": []any{object{"category": "food", "actual": money(32095, "CNY")}}}
	}
	if include["tax_refunds"] == true {
		result["tax_refunds"] = object{"pending_customs": money(200, "JPY"), "customs_confirmed": money(0, "JPY"), "refunded": money(181, "JPY")}
	}
	return result
}

func (f *shareExample) check(t *testing.T, r shareReader, token string, include object) {
	t.Helper()
	got, raw := r.read(t, token, "", 200)
	for i, marker := range f.private {
		if bytes.Contains(raw, []byte(marker)) {
			t.Fatalf("private value %d in public JSON", i)
		}
	}
	want := f.expected(token, include)
	wantFields(t, got, want)
	if len(got) != len(want) {
		t.Fatal("unexpected public book property")
	}
	r.allowed(t, token, f.cover)
	for option, p := range map[string]sharePhoto{"external_photos": f.external, "stay_names": f.hotel} {
		if include[option] == true {
			r.allowed(t, token, p)
		} else {
			for _, field := range []string{"license", "source_url"} {
				if bytes.Contains(raw, []byte(textField(t, p.source, field))) {
					t.Fatalf("hidden photo exposed %s", field)
				}
			}
			r.read(t, token, p.id, 404)
		}
	}
	for _, id := range f.hiddenFiles {
		r.read(t, token, id, 404)
	}
}

func TestB5ShareFullBookAndEachOptIn(t *testing.T) {
	f := fullShareBook(t)
	opened := saveShare(t, f.site, f.owner, f.book, 0, openShare)
	token := textField(t, opened.body, "token")
	include := object{"ledger": false, "tax_refunds": false, "stay_names": false, "external_photos": false, "journals": false}
	wantFields(t, opened.body, object{"include": include})
	r := anonymousShare(t, f.site)
	f.check(t, r, token, include)
	// Even the owner and the owner's write-enabled SDK client must see
	// precisely the same public projection and file permissions.
	for _, credentials := range []struct {
		user    browser
		headers []string
	}{
		{f.owner, nil}, {browser{}, f.bearer()}, {f.owner, f.bearer()},
	} {
		withAuth := r
		withAuth.user, withAuth.headers = credentials.user, credentials.headers
		f.check(t, withAuth, token, include)
	}
	for i, option := range []string{"ledger", "tax_refunds", "ledger", "external_photos", "stay_names", "ledger", "stay_names", "external_photos", "tax_refunds", "ledger"} {
		include[option] = include[option] != true
		patch := ledgerInput(t, object{"include": object{option: include[option]}})
		saved := saveShare(t, f.site, f.peer, f.book, i+1, patch)
		wantFields(t, saved.body, object{"include": include, "token": token, "updated_by_member_id": f.peerID})
		f.check(t, r, token, include)
	}
	f.cleanLogs(t)
	shareLogs(t, f.site, append(f.private, "sample-license", token, f.member, f.peerID, f.train, f.stay, f.cover.id, f.hotel.id, f.external.id)...)
}
