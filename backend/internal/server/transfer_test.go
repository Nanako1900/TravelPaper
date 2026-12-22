package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestDuplicateTransferReturnsOnlyProjectedCurrent(t *testing.T) {
	const code core.Code = "transfer_already_sent"
	current := core.Data{
		"id": core.NewID(), "book_id": core.NewID(), "version": 1,
		"from_member_id": core.NewID(), "to_member_id": core.NewID(),
		"created_at": "2026-12-22T00:00:00Z", "updated_at": "2026-12-22T00:00:00Z",
		"updated_by_member_id": core.NewID(), "status": "sent",
		"amount": core.Data{"currency": "JPY", "amount": 100},
	}
	s, _ := newTestServer(t, "", nil, func(routes *Routes) {
		routes.Handle("GET", "/example", func(*http.Request) (Result, error) {
			return Result{}, &core.Error{Code: code, Current: current, Rule: "private"}
		})
	})
	raw, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	checkJSON(t, request(s, "GET", "/example"), 422,
		`{"error":{"code":"transfer_already_sent","message":"transfer already sent","details":{"current":`+string(raw)+`}}}`)
	for _, incomplete := range []any{nil, "private", core.Data{"status": "sent"}} {
		if status, _ := PublicError(&core.Error{Code: code, Current: incomplete}); status != http.StatusInternalServerError {
			t.Errorf("leaked incomplete transfer details, status = %d", status)
		}
	}
}
