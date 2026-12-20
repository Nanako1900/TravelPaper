package mcp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type delayedBody struct {
	io.Reader
	delay time.Duration
}

func (b *delayedBody) Read(p []byte) (int, error) {
	time.Sleep(b.delay)
	b.delay = 0
	return b.Reader.Read(p)
}

type delayedPhotos struct {
	attachments.Transfer
	delay           time.Duration
	called, applied bool
}

func (s *delayedPhotos) ApplyWithPhotos(ctx context.Context, _ changes.Request, _ []changes.Command, _ string, _ map[int]attachments.Upload) (changes.Result, error) {
	s.called = true
	select {
	case <-ctx.Done():
		return changes.Result{}, ctx.Err()
	case <-time.After(s.delay):
		s.applied = true
		return changes.Result{Status: 200, Body: core.Data{"results": []any{core.Data{"id": core.NewID()}}}}, nil
	}
}

func TestMCPPhotoBatchDeadlineIncludesBodyAndPreservesTheReply(t *testing.T) {
	for _, duration := range []time.Duration{119 * time.Second, 121 * time.Second, 250 * time.Second} {
		t.Run(duration.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g, r := authorized(t)
				f := testkit.New()
				g.actor.UserID, g.actor.Connection.BookIDs = f.Actor.UserID, []string{f.BookID}
				photos := &delayedPhotos{delay: duration}
				h := Handler(f.Engine, NewAccess(g), "https://example.org", photos)
				raw := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"apply_changes","arguments":{"book_id":"` + f.BookID + `","ops":[{"tool":"add_photo","arguments":{"filename":"day.png","mime":"image/png","source_url":"https://example.com/day.png","source_name":"示例之旅","origin":"external","target":{"type":"day","id":"2026-12-01"}}}]}}}`
				const bodyTime = 90 * time.Second
				q := httptest.NewRequestWithContext(t.Context(), http.MethodPost, r.URL.String(), &delayedBody{strings.NewReader(raw), bodyTime})
				q.Header.Set("Authorization", r.Header.Get("Authorization"))
				q.Header.Set("MCP-Protocol-Version", "2025-11-25")
				q.Header.Set("Content-Type", "application/json")
				q.Header.Set("Accept", "application/json, text/event-stream")
				start := time.Now()
				response := send(h, q)
				elapsed := time.Since(start)
				ok := duration+bodyTime < 210*time.Second
				message := response.Body.String()
				if !photos.called || photos.applied != ok || response.Code != 200 || !strings.Contains(message, `"structuredContent"`) || strings.Contains(message, `"unavailable"`) == ok {
					t.Fatal("expected success before the deadline and a structured refusal after it")
				}
				if PostWriteTimeout != 4*time.Minute || elapsed != min(duration+bodyTime, 210*time.Second) {
					t.Fatalf("budget elapsed %s", elapsed)
				}
				t.Logf("read=%s processing=%s elapsed=%s committed=%t", bodyTime, duration, elapsed, photos.applied)
			})
		})
	}
}
