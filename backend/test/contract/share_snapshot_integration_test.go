//go:build integration

package contract_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestB5ShareCannotPublishSnapshotFromBeforeAIBookCreation(t *testing.T) {
	v := visit(t)
	v.edit(t, textField(t, v.grant(t), "id"), `{"can_create_books":true}`, 1)
	v.tools(t, true)
	var input object
	testdb.Require(t, json.Unmarshal([]byte(exampleBook), &input))
	created := v.tool(t, "create_book", input, "")
	book := textField(t, created, "id")
	list := v.call(t, v.owner, "listSnapshots", book, "", 200)
	before := rowsOf(t, list.body, "items", 1)[0]
	wantFields(t, before, object{"kind": "auto_ai", "is_current_final": false})
	path := book + "/" + textField(t, before, "id")
	wantInvalid(t, v.call(t, v.owner, "setFinalSnapshot", path, `{"name":"雾川"}`, 400), "snapshot_id")
	const openFinal = `{"mode":"final","enabled":true}`
	wantRule(t, v.call(t, v.owner, "setShare", book, openFinal, 422, "If-Match", `"0"`), "no_final")
	wantFields(t, v.call(t, v.owner, "getShare", book, "", 200).body, object{"enabled": false, "version": 0, "token": nil})
	saved := saveSnapshot(t, v.site, v.owner, book)
	v.call(t, v.owner, "setFinalSnapshot", book+"/"+saved, "", 201)
	opened := saveShare(t, v.site, v.owner, book, 0, openFinal)
	token := textField(t, opened.body, "token")
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 || opened.body["url"] != v.local.URL+"/s/"+token {
		t.Fatal("invalid final share URL or token encoding")
	}
	got, _ := anonymousShare(t, v.site).read(t, token, "", 200)
	wantFields(t, got, object{"title": "示例之旅", "mode": "final"})
}

func TestB5ShareFinalKeepsAgreedContentAndRechecksLiveFiles(t *testing.T) {
	f := fullShareBook(t)
	include := object{"ledger": true, "tax_refunds": true, "stay_names": true}
	opened := saveShare(t, f.site, f.owner, f.book, 0, ledgerInput(t, object{"enabled": true, "include": include}))
	token := textField(t, opened.body, "token")
	r := anonymousShare(t, f.site)
	f.check(t, r, token, include)
	snapshot := saveSnapshot(t, f.site, f.owner, f.book)
	final := f.call(t, f.peer, "setFinalSnapshot", f.book+"/"+snapshot, "", 201)
	next := uploadSharePhoto(t, f.site, f.peer, f.book, "book", f.book, "own", 4)
	cover := ledgerInput(t, object{"cover_photo_id": next.id})
	f.call(t, f.owner, "patchBook", f.book, cover, 200, "If-Match", `"1"`)
	f.call(t, f.owner, "patchPage", f.book+"/"+f.page, `{"body_md":"sample-live-page"}`, 200, "If-Match", `"1"`)
	f.call(t, f.owner, "patchItem", f.book+"/"+f.train, `{"title":"sample-live-train"}`, 200, "If-Match", `"1"`)
	f.call(t, f.owner, "createExpense", f.book, ledgerExpense, 201)
	f.call(t, f.owner, "patchExpense", f.book+"/"+f.common, `{"tax_refund":{"status":"customs_confirmed"}}`, 200, "If-Match", `"1"`)
	current, _ := r.read(t, token, "", 200)
	wantFields(t, current, object{"cover_photo": next.public(token), "mode": "live", "final_set_at": nil})
	wantFields(t, rowsOf(t, current, "pages", 1)[0], object{"body_md": "sample-live-page"})
	wantFields(t, rowsOf(t, rowsOf(t, current, "days", 5)[0], "items", 2)[0], object{"title": "sample-live-train"})
	wantMoney(t, obj(t, current["spending"]), "total", "CNY", 32295)
	wantMoney(t, obj(t, current["tax_refunds"]), "customs_confirmed", "JPY", 200)
	r.allowed(t, token, next)
	r.read(t, token, f.cover.id, 404)
	locked := saveShare(t, f.site, f.peer, f.book, 1, `{"mode":"final"}`)
	wantFields(t, locked.body, object{"mode": "final", "token": token})
	expected := f.expected(token, include)
	expected["mode"], expected["final_set_at"] = "final", final.body["created_at"]
	agreed, _ := r.read(t, token, "", 200)
	wantFields(t, agreed, expected)
	r.read(t, token, next.id, 404)
	r.allowed(t, token, f.cover)
	r.read(t, token, f.external.id, 404)
	r.allowed(t, token, f.hotel)
	f.call(t, f.owner, "deleteAttachment", f.book+"/"+f.cover.id, "", 204, "If-Match", `"1"`)
	expected["cover_photo"] = nil
	after, _ := r.read(t, token, "", 200)
	wantFields(t, after, expected)
	r.read(t, token, f.cover.id, 404)
	r.read(t, token, next.id, 404)
	r.read(t, token, f.external.id, 404)
	r.allowed(t, token, f.hotel)
	snapshotUndo(t, f.site, f.owner, f.book, final, 1)
	r.rejected(t, token, f.external.id)
	f.cleanLogs(t)
	shareLogs(t, f.site, token, next.id, "sample-live-page", "sample-live-train")
}

// Model a new entity field through a test-only versioned edit. Read the
// stored JSON back separately so that a lost edit cannot pass this test.
func TestB5ShareFutureFieldsInStoredItemRemainPrivate(t *testing.T) {
	s := devSite(t)
	const marker = "sample-future-value"
	s.engine.Register("addFutureField", changes.Policy{}, func(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
		row, err := ed.Check("item", cmd.Target, cmd.Version)
		if err != nil {
			return changes.Result{}, err
		}
		row.Data["future_field"] = marker
		core.Object(row.Data["time"])["future_field"] = marker
		core.Object(row.Data["transport"])["future_field"] = marker
		_, err = ed.Update(row, cmd.Version, row.Data)
		return changes.Result{}, err
	})
	a := s.login(t, "阿树")
	uid := textField(t, s.call(t, a, "getMe", "", "", 200).body, "id")
	book := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	const input = `{"date":"2026-12-01","title":"雾川","type":"transport","time":{"kind":"exact","start":"12:00"},
        "transport":{"from":"雾川","to":"星原","service":"示例之旅","pax":1}}`
	id := textField(t, s.call(t, a, "createItem", book, input, 201).body, "id")
	token := newShareToken(t, saveShare(t, s, a, book, 0, openShare))
	r := anonymousShare(t, s)
	baseline, before := r.read(t, token, "", 200)
	item := rowsOf(t, rowsOf(t, baseline, "days", 5)[0], "items", 1)[0]
	wantFields(t, item, object{"id": id, "title": "雾川", "time": object{"kind": "exact", "start": "12:00"}})
	wantFields(t, obj(t, item["transport"]), object{"from": "雾川", "to": "星原", "service": "示例之旅"})
	version := int64(1)
	req := changes.Request{BookID: book, Actor: core.Actor{UserID: uid, Via: core.Web}}
	result, err := s.engine.Execute(t.Context(), req, changes.Command{Name: "addFutureField", Target: id, Version: &version})
	testdb.Require(t, err)
	var stored bool
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT version=2 AND data->>'future_field'=$3
        AND data#>>'{time,future_field}'=$3 AND data#>>'{transport,future_field}'=$3
        FROM tp_items WHERE book_id=$1 AND entity_key=$2`, book, id, marker).Scan(&stored))
	if !stored || result.GroupID == "" {
		t.Fatal("future fields were not persisted by the test edit")
	}
	_, after := r.read(t, token, "", 200)
	if !bytes.Equal(before, after) {
		t.Fatal("adding private fields changed the anonymous response")
	}
}
