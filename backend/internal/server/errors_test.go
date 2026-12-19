package server

import (
	"errors"
	"net/http"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestDomainErrorEnvelopes(t *testing.T) {
	const internal = `{"error":{"code":"internal","message":"internal error","details":{}}}`
	for _, tt := range []struct {
		err    error
		status int
		want   string
	}{
		{&core.Error{Code: core.InvalidRequest, Fields: []string{"name"}}, 400,
			`{"error":{"code":"invalid_request","message":"invalid request","details":{"fields":["name"]}}}`},
		{&core.Error{Code: core.Unauthenticated}, 401,
			`{"error":{"code":"unauthenticated","message":"unauthenticated","details":{}}}`},
		{&core.Error{Code: core.Forbidden}, 403,
			`{"error":{"code":"forbidden","message":"forbidden","details":{}}}`},
		{&core.Error{Code: core.HumanOnly}, 403,
			`{"error":{"code":"human_only","message":"human only","details":{}}}`},
		{&core.Error{Code: core.NotFound}, 404,
			`{"error":{"code":"not_found","message":"not found","details":{}}}`},
		{&core.Error{Code: core.VersionConflict, Current: map[string]int{"version": 2}}, 409,
			`{"error":{"code":"version_conflict","message":"version conflict","details":{"current":{"version":2}}}}`},
		{&core.Error{Code: core.NeedsSecondApproval}, 409,
			`{"error":{"code":"needs_second_approval","message":"needs second approval","details":{}}}`},
		{&core.Error{Code: core.BookArchived}, 409,
			`{"error":{"code":"book_archived","message":"book archived","details":{}}}`},
		{&core.Error{Code: core.RuleViolation, Rule: "member_already_claimed"}, 422,
			`{"error":{"code":"rule_violation","message":"rule violation","details":{"rule":"member_already_claimed"}}}`},
		{&core.Error{Code: core.RateLimited}, 429,
			`{"error":{"code":"rate_limited","message":"rate limited","details":{}}}`},
		{&core.Error{Code: core.Internal, Rule: "private"}, 500, internal},
		{&core.Error{Code: "unknown_private"}, 500, internal},
		{errors.New("untrusted driver text"), 500, internal},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			s, _ := newTestServer(t, "", nil, func(routes *Routes) {
				routes.Handle("GET", "/example", func(*http.Request) (Result, error) { return Result{}, tt.err })
			})
			checkJSON(t, request(s, "GET", "/example"), tt.status, tt.want)
		})
	}
}

func TestIncompletePublicDetailsFailClosed(t *testing.T) {
	for _, code := range []core.Code{core.InvalidRequest, core.VersionConflict, core.RuleViolation} {
		s, _ := newTestServer(t, "", nil, func(routes *Routes) {
			routes.Handle("GET", "/incomplete", func(*http.Request) (Result, error) {
				return Result{}, &core.Error{Code: code}
			})
		})
		checkJSON(t, request(s, "GET", "/incomplete"), 500, `{"error":{"code":"internal","message":"internal error","details":{}}}`)
	}
}
