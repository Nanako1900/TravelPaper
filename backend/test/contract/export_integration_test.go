//go:build integration

package contract_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func exportResponse(t *testing.T, s *site, who browser, book, format, method string, status int, headers ...string) []byte {
	t.Helper()
	r := s.request(t, who, "exportBook", book+"?format="+format, "", headers...)
	r.Method = method
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	h := w.Header()
	if w.Code != status || h.Get("X-Request-ID") == "" || h.Get("X-Change-Set") != "" {
		t.Fatalf("%s %s status %d, want %d with a request ID and no change set", method, format, w.Code, status)
	}
	if method == http.MethodGet {
		response := s.check(t, "exportBook", w, status)
		if status != 200 {
			wantProblem(t, response, map[int]string{401: "unauthenticated", 404: "not_found"}[status], nil)
		}
	}
	if status != 200 {
		if h.Get("Content-Disposition") != "" {
			t.Fatal("denied export disclosed download metadata")
		}
		return nil
	}
	media, ext := "text/markdown; charset=utf-8", ".md"
	if format == "archive" {
		media, ext = "application/zip", ".zip"
	}
	kind, params, err := mime.ParseMediaType(h.Get("Content-Disposition"))
	if err != nil || kind != "attachment" || params["filename"] != "示例之旅"+ext || len(h.Values("Content-Disposition")) != 1 {
		t.Fatalf("%s %s has incorrect download name", method, format)
	}
	if h.Get("Content-Type") != media || h.Get("Cache-Control") != "private, no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%s %s has incorrect media type or cache headers", method, format)
	}
	if method == http.MethodHead && w.Body.Len() != 0 {
		t.Fatal("HEAD emitted file bytes")
	}
	return w.Body.Bytes()
}

func TestB5ExportMemberAccessAndHEAD(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, a, book)
	outside := s.login(t, "团团")
	other := s.call(t, outside, "createBook", "", exampleBook, 201)
	s.call(t, outside, "getBook", textField(t, other.body, "id"), "", 200)
	for _, format := range []string{"markdown", "archive"} {
		t.Run(format, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				exportResponse(t, s, browser{}, book, format, method, 401)
				exportResponse(t, s, outside, book, format, method, 404)
				exportResponse(t, s, outside, core.NewID(), format, method, 404)
				exportResponse(t, s, peer, book, format, method, 200)
			}
		})
	}
	s.call(t, peer, "leaveBook", book, "", 200, "If-Match", `"1"`)
	s.call(t, a, "archiveBook", book, "", 200, "If-Match", `"1"`)
	for _, format := range []string{"markdown", "archive"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			exportResponse(t, s, peer, book, format, method, 404)
			exportResponse(t, s, a, book, format, method, 200)
		}
	}
}

func TestB5ExportRequiresOneFormat(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	for _, query := range []string{
		"", "?format=", "?format=pdf", "?format=markdown&format=archive",
		"?format=archive&format=archive", "?format=markdown&other=1", "?format=archive&%zz",
	} {
		t.Run("query"+query, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, s.request(t, a, "exportBook", book+query, ""))
			s.queryError(t, w, "format")
			if w.Header().Get("Content-Disposition") != "" || w.Header().Get("X-Change-Set") != "" || w.Header().Get("X-Request-ID") == "" {
				t.Fatal("incorrect headers on invalid format")
			}
		})
	}
}

// Give each upload different pixels so assigning the wrong object to an
// otherwise correct attachment ID cannot pass the byte comparison.
func exportPNG(t *testing.T, width int, name string) b4Form {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, 4))); err != nil {
		t.Fatal(err)
	}
	return b4Form{filename: name + ".png", media: "image/png", file: buf.Bytes()}
}

type exportMember struct {
	user                               browser
	expense, inbox, receipt, discarded reply
}

func exportPrivate(t *testing.T, v *sdkVisit, user browser, name string, width int) exportMember {
	t.Helper()
	body := strings.Replace(personalExpense, "星原", name+"个人花费", 1)
	expense := v.call(t, user, "createExpense", v.book, body, 201)
	inbox := exportPNG(t, width, name+"待整理").send(t, v.site, user, "uploadAttachment", v.book, 201)
	f := exportPNG(t, width+1, name+"小票")
	f.target = b4Target("expense", textField(t, expense.body, "id"))
	receipt := f.send(t, v.site, user, "uploadAttachment", v.book, 201)
	wantFields(t, receipt.body, object{"visibility": "private", "role": "receipt"})
	wantFields(t, inbox.body, object{"visibility": "private", "role": "inbox"})
	discarded := v.call(t, user, "createExpense", v.book, strings.Replace(body, "个人花费", "已删花费", 1), 201)
	v.call(t, user, "deleteExpense", v.book+"/"+textField(t, discarded.body, "id"), "", 204, "If-Match", `"1"`)
	return exportMember{user, expense, inbox, receipt, discarded}
}

func (m exportMember) privateValues(t *testing.T) []string {
	t.Helper()
	out := []string{
		textField(t, m.expense.body, "description"), textField(t, m.discarded.body, "description"),
		textField(t, m.inbox.body, "filename"), textField(t, m.receipt.body, "filename"),
	}
	for _, r := range []reply{m.expense, m.inbox, m.receipt, m.discarded} {
		out = append(out, textField(t, r.body, "id"), r.header.Get("X-Change-Set"))
	}
	return out
}

func exportExcludes(t *testing.T, data []byte, values []string) {
	t.Helper()
	for _, value := range values {
		if value == "" || bytes.Contains(data, []byte(value)) {
			t.Fatal("missing test marker or private data in export")
		}
	}
}

func exportRow(t *testing.T, d object, field, id string) object {
	t.Helper()
	for _, value := range exportArray(t, d, field) {
		row := obj(t, value)
		if row["id"] == id {
			return row
		}
	}
	t.Fatalf("missing row in %s", field)
	return nil
}

func exportUnzip(t *testing.T, data []byte, forbidden []string) map[string][]byte {
	t.Helper()
	exportExcludes(t, data, forbidden)
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string][]byte)
	for _, file := range z.File {
		if _, exists := out[file.Name]; exists {
			t.Fatal("duplicate ZIP entry")
		}
		raw, readErr := fs.ReadFile(z, file.Name)
		if readErr != nil {
			t.Fatal("could not read ZIP entry")
		}
		exportExcludes(t, raw, forbidden)
		out[file.Name] = raw
	}
	return out
}

func exportDocument(t *testing.T, data []byte) object {
	t.Helper()
	var d object
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatal("missing or invalid archive document")
	}
	return d
}

type exportTrip struct {
	*sdkVisit
	shared, voucher, removed reply
	snapshot                 string
	protected                []string
}

func newExportTrip(t *testing.T, v *sdkVisit) exportTrip {
	t.Helper()
	trip := exportTrip{sdkVisit: v}
	invite := v.call(t, v.owner, "getInvite", v.book, "", 200)
	token, ok := strings.CutPrefix(textField(t, invite.body, "url"), v.local.URL+"/join/")
	if !ok {
		t.Fatal("missing invitation token")
	}
	share := v.call(t, v.peer, "setShare", v.book, `{"enabled":true}`, 200, "If-Match", `"0"`)
	trip.protected = []string{token, textField(t, share.body, "token"), v.owner.token, v.owner.csrf, v.peer.token, v.peer.csrf, v.access, v.refresh}
	for _, who := range []browser{v.owner, v.peer} {
		trip.protected = append(trip.protected, textField(t, v.call(t, who, "getMe", "", "", 200).body, "id"))
	}
	from, to := itineraryPair(t, v.site, v.owner, v.book)
	v.call(t, v.owner, "upsertLeg", v.book, itineraryRoute(from, to), 201)
	booking := v.call(t, v.owner, "createBooking", v.book, itineraryBooking, 201)
	form := b4Form{filename: "示例之旅.jpg", media: "image/jpeg", file: b4CameraJPEG(t), target: b4Target("booking", textField(t, booking.body, "id"))}
	trip.voucher = form.send(t, v.site, v.peer, "uploadAttachment", v.book, 201)
	wantFields(t, trip.voucher.body, object{"role": "voucher", "visibility": "book"})
	for _, file := range b4Objects(t, v.site, 5) {
		trip.protected = append(trip.protected, file.Name())
	}
	trip.shared = v.call(t, v.owner, "createExpense", v.book, ledgerExpense, 201)
	v.call(t, v.owner, "setRate", v.book+"/JPY", ledgerRate, 201)
	member := obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"])
	v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(textField(t, member, "me"), v.member, 100), 201)
	v.call(t, v.owner, "createPage", v.book, `{"title":"雾川","body_md":"**雾川**","pinned_date":"2026-12-02"}`, 201)
	v.call(t, v.peer, "createPage", v.book, `{"title":"星原","body_md":"<b>星原</b>"}`, 201)
	// Write in reverse member order. The ZIP must match GET /journal
	// regardless of which author wrote first.
	v.call(t, v.peer, "writeJournal", v.book+"/"+b5Day, `{"body_md":"小禾手记"}`, 200)
	v.call(t, v.owner, "writeJournal", v.book+"/"+b5Day, `{"body_md":"阿树手记"}`, 200)
	trip.removed = v.call(t, v.owner, "createPage", v.book, `{"title":"示例之旅","body_md":"雾川旧稿"}`, 201)
	trip.snapshot = saveSnapshot(t, v.site, v.peer, v.book)
	v.call(t, v.owner, "deletePage", v.book+"/"+textField(t, trip.removed.body, "id"), "", 204, "If-Match", `"1"`)
	return trip
}

func (v exportTrip) checkCurrent(t *testing.T, member exportMember, d object) {
	t.Helper()
	get := func(op, suffix string) object {
		t.Helper()
		return v.call(t, member.user, op, v.book+suffix, "", 200).body
	}
	overview := get("getBook", "")
	day := get("getDay", "/2026-12-01")
	wantFields(t, d, object{
		"book": overview["book"], "members": overview["members"], "days": overview["days"],
		"items": day["items"], "legs": day["legs"], "bookings": get("listBookings", "")["items"],
		"rates": get("listRates", "")["rates"], "transfers": get("getSettlement", "")["transfers"],
		"pages": get("listPages", "")["items"], "journals": get("listJournals", "/"+b5Day)["entries"],
	})
	rowsOf(t, d, "expenses", 2)
	for _, expense := range []reply{v.shared, member.expense} {
		id := textField(t, expense.body, "id")
		wantFields(t, exportRow(t, d, "expenses", id), get("getExpense", "/"+id))
	}
}

func (v exportTrip) checkFiles(t *testing.T, member exportMember, current, past object, files map[string][]byte) {
	t.Helper()
	visible := []reply{member.inbox, member.receipt, v.voucher}
	if len(files) != len(visible)+2 {
		t.Fatal("unexpected ZIP entry count")
	}
	rowsOf(t, current, "attachments", len(visible))
	rowsOf(t, past, "attachments", len(visible))
	for _, a := range visible {
		id := textField(t, a.body, "id")
		wantFields(t, exportRow(t, current, "attachments", id), a.body)
		wantFields(t, exportRow(t, past, "attachments", id), object{"role": a.body["role"], "target": a.body["target"]})
		name := "attachments/" + id + "-" + textField(t, a.body, "filename")
		w := httptest.NewRecorder()
		v.handler.ServeHTTP(w, v.request(t, member.user, "getAttachmentContent", v.book+"/"+id, ""))
		v.check(t, "getAttachmentContent", w, 200)
		if !bytes.Equal(files[name], w.Body.Bytes()) {
			t.Fatal("missing file or archived bytes differ from authorized download")
		}
	}
}

func (v exportTrip) checkHistory(t *testing.T, member exportMember, current, history object) object {
	t.Helper()
	// The fixture has fewer than twenty operations per group, so the
	// activity previews contain the full details of each visible change.
	for field, op := range map[string]string{"changes": "listChanges", "trash": "listTrash", "snapshots": "listSnapshots"} {
		listed := v.call(t, member.user, op, v.book+"?limit=100", "", 200).body
		wantFields(t, listed, object{"next_cursor": nil})
		if field != "snapshots" {
			wantFields(t, history, object{field: listed["items"]})
			continue
		}
		metas := exportArray(t, listed, "items")
		rowsOf(t, current, field, len(metas))
		for _, value := range metas {
			meta := obj(t, value)
			wantFields(t, exportRow(t, current, field, textField(t, meta, "id")), meta)
		}
	}
	removed := textField(t, v.removed.body, "id")
	trash := rowsOf(t, history, "trash", 2)
	wantFields(t, trash[0], object{"entity": "page", "entity_id": removed})
	wantFields(t, trash[1], object{"entity": "expense", "entity_id": member.discarded.body["id"]})
	past := obj(t, exportRow(t, current, "snapshots", v.snapshot)["data"])
	wantFields(t, exportRow(t, past, "pages", removed), v.removed.body)
	wantFields(t, past, object{"expenses": current["expenses"], "journals": current["journals"]})
	return past
}

func TestB5ExportMemberDataSnapshotsAndOriginals(t *testing.T) {
	v := visit(t)
	owner := exportPrivate(t, v, v.owner, "阿树", 4)
	peer := exportPrivate(t, v, v.peer, "小禾", 6)
	trip := newExportTrip(t, v)
	// A read-only grant can only export its selected book. Pair the token
	// with the other member's cookie to ensure their private files never mix.
	other := v.call(t, v.owner, "createBook", "", exampleBook, 201)
	grant := v.edit(t, textField(t, v.grant(t), "id"), `{"access":"read"}`, 1)
	wantFields(t, grant, object{"access": "read", "book_ids": []any{v.book}})
	for _, format := range []string{"markdown", "archive"} {
		exportResponse(t, v.site, v.owner, textField(t, other.body, "id"), format, http.MethodGet, 404, v.bearer()...)
	}
	for _, tc := range []struct {
		name           string
		viewer, hidden exportMember
		cookie         browser
		headers        []string
	}{
		{"owner", owner, peer, v.owner, nil},
		{"peer", peer, owner, v.peer, nil},
		{"bearer", owner, peer, browser{}, v.bearer()},
		{"bearer-with-peer-cookie", owner, peer, v.peer, v.bearer()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forbidden := append(tc.hidden.privateValues(t), trip.protected...)
			md := exportResponse(t, v.site, tc.cookie, v.book, "markdown", http.MethodGet, 200, tc.headers...)
			exportExcludes(t, md, append(forbidden, "雾川旧稿", "<b>"))
			for _, part := range []string{"# 示例之旅", "18:00", "- → 步行\n", "**雾川**", "&lt;b&gt;星原&lt;/b&gt;", "阿树手记", "小禾手记"} {
				if !bytes.Contains(md, []byte(part)) {
					t.Fatal("missing book, itinerary, page or journal in Markdown")
				}
			}
			data := exportResponse(t, v.site, tc.cookie, v.book, "archive", http.MethodGet, 200, tc.headers...)
			files := exportUnzip(t, data, forbidden)
			current := exportDocument(t, files["book.json"])
			history := exportDocument(t, files["history.json"])
			trip.checkCurrent(t, tc.viewer, current)
			past := trip.checkHistory(t, tc.viewer, current, history)
			trip.checkFiles(t, tc.viewer, current, past, files)
		})
	}
	v.cleanLogs(t)
}

func TestMarkdownExportUsesReadingLabelsOnlyForLegs(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	from, to := itineraryPair(t, s, owner, book)
	input := strings.Replace(itineraryRoute(from, to), "walk", "metro", 1)
	input = strings.TrimSuffix(input, "}") + `,"minutes":20,"line":"雾川"}`
	leg := s.call(t, owner, "upsertLeg", book, input, 201)
	wantFields(t, leg.body, object{"mode": "metro", "minutes": 20, "line": "雾川"})
	text := string(exportResponse(t, s, owner, book, "markdown", http.MethodGet, 200))
	if !strings.Contains(text, "\n- → 地铁 · 雾川 · 20 分钟\n") || strings.Contains(text, "metro") || strings.Contains(text, "20 min") {
		t.Fatalf("unexpected Markdown leg in %q", text)
	}
	t.Log("GET export?format=markdown 200, → 地铁 · 雾川 · 20 分钟")
}
