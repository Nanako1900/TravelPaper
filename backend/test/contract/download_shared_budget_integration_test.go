//go:build integration

package contract_test

import "testing"

func TestSlowPublicPhotoSharesFileBudgetWithWebAndMCP(t *testing.T) {
	v := visit(t)
	cover := uploadSharePhoto(t, v.site, v.owner, v.book, "book", v.book, "own", 6)
	saved := saveShare(t, v.site, v.owner, v.book, 0, openShare)
	token := textField(t, saved.body, "token")
	wantFields(t, saved.body, object{"url": v.local.URL + "/s/" + token})
	private := b4PNG(t).send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	id := textField(t, private.body, "id")
	path := v.book + "/" + id
	release := holdDownload(t, v.site, browser{}, "getPublicPhoto", token+"/"+cover.id)
	defer release()
	for range 3 {
		defer holdDownload(t, v.site, v.owner, "getAttachmentContent", path)()
	}
	expectBusyDownload(t, v.site, browser{}, "getPublicPhoto", token+"/"+cover.id)
	anonymousShare(t, v.site).read(t, token, id, 404)
	v.tool(t, "get_attachment", object{"book_id": v.book, "attachment_id": id}, "rate_limited")
	release()
	v.readImages(t, id, object{"id": id, "mime": "image/png"}, 1)
	b4Thumb(t, v.site, v.owner, path)
}
