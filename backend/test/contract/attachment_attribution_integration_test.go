//go:build integration

package contract_test

import "testing"

// Filing publishes the resulting file. Its former inbox entry and the
// operation taking it out of that inbox can only be read by the uploader.
func TestB4FilingBaselineOnlyLinksReadableActivity(t *testing.T) {
	v := visit(t)
	id := textField(t, v.call(t, v.owner, "createItem", v.book, itineraryItem, 201).body, "id")
	src := saveSnapshot(t, v.site, v.owner, v.book)
	final := textField(t, v.call(t, v.owner, "setFinalSnapshot", v.book+"/"+src, "", 201).body, "id")
	file := b4PNG(t).send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	posted := v.tool(t, "file_inbox_item", object{"book_id": v.book, "attachment_id": file.body["id"], "version": 1, "target": b4Target("item", id)}, "")
	group := textField(t, posted, "change_set_id")
	for _, tc := range []struct {
		reader     browser
		ai, status int
	}{{v.owner, 1, 200}, {v.peer, 0, 404}} {
		b4Download(t, v.site, tc.reader, v.book+"/"+textField(t, file.body, "id"), "getAttachmentContent", "image/png", `inline; filename="image.png"`)
		v.call(t, tc.reader, "getChangeSet", v.book+"/"+group, "", tc.status)
		overview := obj(t, v.call(t, tc.reader, "getBook", v.book, "", 200).body["book"])
		base := obj(t, overview["baseline"])
		wantFields(t, base, object{"changes_since": 1, "ai_changes_since": tc.ai})
		for _, h := range rowsOf(t, base, "highlights", tc.ai) {
			wantFields(t, h, object{"change_set_id": group, "op_count": 1, "summary": nil})
		}
		for _, q := range []struct {
			suffix string
			total  int
		}{{"", 1}, {"&via_ai_only=true", tc.ai}} {
			report := v.call(t, tc.reader, "compareVersions", v.book+"?from="+final+q.suffix, "", 200)
			wantFields(t, obj(t, report.body["summary"]), object{"total": q.total, "via_ai": tc.ai})
		}
	}
}
