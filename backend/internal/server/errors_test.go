package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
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

func TestConflictRequiresVersionedJSONObject(t *testing.T) {
	type entity struct {
		Version int `json:"version"`
	}
	const internal = `{"error":{"code":"internal","message":"internal error","details":{}}}`
	const conflict = `{"error":{"code":"version_conflict","message":"version conflict","details":{"current":{"version":0}}}}`
	for _, tt := range []struct {
		name    string
		current any
		status  int
		body    string
	}{
		{"day zero", &entity{}, 409, conflict},
		{"typed nil", (*entity)(nil), 500, internal},
		{"encoded object", json.RawMessage(`{"version":0}`), 409, conflict},
		{"encoded null", json.RawMessage("null"), 500, internal},
		{"array", []entity{{}}, 500, internal},
		{"text", "private", 500, internal},
		{"empty", struct{}{}, 500, internal},
		{"negative version", &entity{-1}, 500, internal},
		{"version too large", json.RawMessage(`{"version":1000000000000000}`), 500, internal},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestServer(t, "", nil, func(routes *Routes) {
				routes.Handle("GET", "/conflict", func(*http.Request) (Result, error) {
					return Result{}, &core.Error{Code: core.VersionConflict, Current: tt.current}
				})
			})
			checkJSON(t, request(s, "GET", "/conflict"), tt.status, tt.body)
		})
	}
}

func TestFieldAndRuleDetailsRespectContractBounds(t *testing.T) {
	keys := make([]string, 129)
	for i := range keys {
		keys[i] = fmt.Sprintf("items.%d", i)
	}
	for _, tc := range []struct {
		name   string
		e      *core.Error
		status int
	}{
		{"max fields", &core.Error{Code: core.InvalidRequest, Fields: keys[:128]}, 400},
		{"too many", &core.Error{Code: core.InvalidRequest, Fields: keys}, 500},
		{"max field", &core.Error{Code: core.InvalidRequest, Fields: []string{strings.Repeat("名", 128)}}, 400},
		{"long field", &core.Error{Code: core.InvalidRequest, Fields: []string{strings.Repeat("名", 129)}}, 500},
		{"empty field", &core.Error{Code: core.InvalidRequest, Fields: []string{""}}, 500},
		{"duplicate", &core.Error{Code: core.InvalidRequest, Fields: []string{"title", "title"}}, 500},
		{"declared rule", &core.Error{Code: core.RuleViolation, Rule: "invalid_move_target"}, 422},
		{"unknown rule", &core.Error{Code: core.RuleViolation, Rule: "unexpected_rule"}, 500},
		{"max length undeclared rule", &core.Error{Code: core.RuleViolation, Rule: strings.Repeat("a", 100)}, 500},
		{"long rule", &core.Error{Code: core.RuleViolation, Rule: strings.Repeat("a", 101)}, 500},
		{"wrong rule alphabet", &core.Error{Code: core.RuleViolation, Rule: "Not_a_rule"}, 500},
		{"wrong rule start", &core.Error{Code: core.RuleViolation, Rule: "1_rule"}, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, p := classify(tc.e)
			if status != tc.status {
				t.Fatalf("got HTTP %d, want %d", status, tc.status)
			}
			if status == 500 && (p.Code != core.Internal || p.Message != "internal error" || p.Details == nil || len(p.Details) != 0) {
				t.Fatal("invalid public details should yield a generic internal error")
			}
		})
	}
}
