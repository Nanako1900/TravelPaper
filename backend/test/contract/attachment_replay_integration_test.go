//go:build integration

package contract_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestB4KeyedUploadsReplayAfterArchiveWithoutOpeningWrites(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	cases := []struct {
		op       string
		form     b4Form
		original reply
	}{{op: "uploadAttachment", form: b4PNG(t)}, {op: "addPhoto", form: b4Photo(t, "book", book)}}
	for i, tc := range cases {
		cases[i].original = tc.form.send(t, s, a, tc.op, book, 201, "Idempotency-Key", tc.op)
	}
	s.call(t, a, "archiveBook", book, "", 200, "If-Match", `"1"`)
	for _, tc := range cases {
		t.Run(tc.op, func(t *testing.T) {
			wantReplay(t, tc.original, tc.form.send(t, s, a, tc.op, book, 201, "Idempotency-Key", tc.op))
			wantProblem(t, tc.form.send(t, s, a, tc.op, book, 409, "Idempotency-Key", "new"), "book_archived", nil)
		})
	}
	rowsOf(t, s.call(t, a, "listInbox", book, "", 200).body, "items", 1)
}

func TestB4ReuploadRequiresAnIntactDuplicate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		damaged bool
		copies  int
	}{{"missing", false, 1}, {"corrupt", true, 2}} {
		t.Run(tc.name, func(t *testing.T) {
			s, a, book, _ := newItinerary(t)
			f := b4PNG(t)
			orig := f.send(t, s, a, "uploadAttachment", book, 201)
			id := textField(t, orig.body, "id")
			before := b4Download(t, s, a, book+"/"+id, "getAttachmentContent", "image/png", `inline; filename="image.png"`)
			key := b4Objects(t, s, 1)[0].Name()
			if err := s.store.Delete(t.Context(), key); err != nil {
				t.Fatal(err)
			}
			if tc.damaged {
				if err := s.store.Put(t.Context(), key, []byte("雾川")); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				saved := f.send(t, s, a, "uploadAttachment", book, 201)
				now := textField(t, saved.body, "id")
				got := b4Download(t, s, a, book+"/"+now, "getAttachmentContent", "image/png", `inline; filename="image.png"`)
				if now == id || !bytes.Equal(before, got) {
					t.Fatal("new attachment does not serve the original bytes")
				}
				b4Objects(t, s, tc.copies)
			}
		})
	}
}

func TestB4ConcurrentDuplicateKeepsOneReadableObject(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	pair := []*http.Request{}
	for range 2 {
		pair = append(pair, b4PNG(t).request(t, s, a, "uploadAttachment", book))
	}
	done := make(chan *httptest.ResponseRecorder, 2)
	start := make(chan struct{})
	for _, r := range pair {
		go func() {
			<-start
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, r)
			done <- w
		}()
	}
	close(start)
	var bodies [][]byte
	for range pair {
		saved := s.check(t, "uploadAttachment", <-done, 201)
		path := book + "/" + textField(t, saved.body, "id")
		bodies = append(bodies, b4Download(t, s, a, path, "getAttachmentContent", "image/png", `inline; filename="image.png"`))
	}
	if !bytes.Equal(bodies[0], bodies[1]) {
		t.Fatal("different content after concurrent upload")
	}
	b4Objects(t, s, 1)
	rowsOf(t, s.call(t, a, "listInbox", book, "", 200).body, "items", 2)
}

func TestB4BearerUploadReplayRequiresCurrentWriteGrant(t *testing.T) {
	v := visit(t)
	grant := textField(t, v.grant(t), "id")
	send := func(t *testing.T, op string, key string, status int) reply {
		t.Helper()
		form := b4PNG(t)
		if op == "addPhoto" {
			form = b4Photo(t, "book", v.book)
		}
		headers := append(v.bearer(), "Idempotency-Key", key)
		return form.send(t, v.site, browser{}, op, v.book, status, headers...)
	}
	uploads := []string{"uploadAttachment", "addPhoto"}
	first := map[string]reply{}
	for _, op := range uploads {
		first[op] = send(t, op, op, 201)
	}
	v.call(t, v.owner, "archiveBook", v.book, "", 200, "If-Match", `"1"`)
	for _, op := range uploads {
		t.Run(op, func(t *testing.T) {
			v.call(t, browser{}, "getAttachment", v.book+"/"+textField(t, first[op].body, "id"), "", 200, v.bearer()...)
			wantReplay(t, first[op], send(t, op, op, 201))
			wantProblem(t, send(t, op, "fresh", 409), "book_archived", nil)
		})
	}
	v.edit(t, grant, `{"access":"read"}`, 1)
	for _, op := range uploads {
		wantProblem(t, send(t, op, op, 403), "forbidden", nil)
	}
}
