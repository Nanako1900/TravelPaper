//go:build integration

package contract_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Hold a response after the database and storage reads. A slow client still
// owns the allocated buffers until the final write returns.
type stalledDownload struct {
	*httptest.ResponseRecorder
	first          sync.Once
	ready, release chan struct{}
}

func (w *stalledDownload) Write(p []byte) (int, error) {
	w.first.Do(func() { close(w.ready); <-w.release })
	return w.ResponseRecorder.Write(p)
}

func holdDownload(t *testing.T, s *site, who browser, op, path string) func() {
	t.Helper()
	req := s.request(t, who, op, path, "")
	w := &stalledDownload{ResponseRecorder: httptest.NewRecorder(), ready: make(chan struct{}), release: make(chan struct{})}
	done := make(chan struct{})
	go func() { defer close(done); s.handler.ServeHTTP(w, req) }()
	end := sync.OnceFunc(func() {
		close(w.release)
		select {
		case <-done:
			if w.Code != http.StatusOK {
				t.Errorf("held %s returned %d", op, w.Code)
			}
		case <-time.After(10 * time.Second):
			t.Error("blocked response not released")
		}
	})
	t.Cleanup(end)
	select {
	case <-w.ready:
	case <-done:
		t.Fatalf("%s finished without streaming", op)
	case <-time.After(10 * time.Second):
		t.Fatalf("%s never reached output", op)
	}
	return end
}

func expectBusyDownload(t *testing.T, s *site, who browser, op, path string) {
	t.Helper()
	out := s.call(t, who, op, path, "", 429)
	wantProblem(t, out, "rate_limited", nil)
	if out.header.Get("Retry-After") != "5" || out.header.Get("Content-Disposition") != "" {
		t.Fatal("retry time missing or binary headers already committed")
	}
}

func TestFileReadBudgetCoversSlowResponsesAndDoesNotRevealPrivateFiles(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, book)
	inbox := b4PNG(t).send(t, s, owner, "uploadAttachment", book, 201)
	path := book + "/" + textField(t, inbox.body, "id")
	other, otherOwner, otherBook, _ := newItinerary(t)
	second := b4PNG(t).send(t, other, otherOwner, "uploadAttachment", otherBook, 201)
	secondPath := otherBook + "/" + textField(t, second.body, "id")
	release := holdDownload(t, s, owner, "getAttachmentContent", path)
	defer release()
	for range 3 {
		defer holdDownload(t, s, owner, "getAttachmentThumbnail", path)()
	}
	wantProblem(t, s.call(t, peer, "getAttachmentThumbnail", path, "", 404), "not_found", nil)
	expectBusyDownload(t, other, otherOwner, "getAttachmentContent", secondPath)
	expectBusyDownload(t, s, owner, "getAttachmentThumbnail", path)
	release()
	b4Thumb(t, other, otherOwner, secondPath)
}

func TestArchiveBudgetIsGlobalAndDoesNotBlockMarkdownOrRevealBooks(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	other, who, id, _ := newItinerary(t)
	stranger := other.login(t, "小禾")
	release := holdDownload(t, s, owner, "exportBook", book+"?format=archive")
	defer release()
	wantProblem(t, other.call(t, stranger, "exportBook", id+"?format=archive", "", 404), "not_found", nil)
	exportResponse(t, other, who, id, "markdown", http.MethodGet, 200)
	expectBusyDownload(t, other, who, "exportBook", id+"?format=archive")
	release()
	exportResponse(t, other, who, id, "archive", http.MethodGet, 200)
}
