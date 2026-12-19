package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

var (
	errMethod      = errors.New("method not allowed")
	errUnavailable = errors.New("service unavailable")
	errTooLarge    = errors.New("request body too large")
)

type problem struct {
	Code    core.Code      `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
}

var statusByCode = map[core.Code]int{
	core.InvalidRequest:      http.StatusBadRequest,
	core.Unauthenticated:     http.StatusUnauthorized,
	core.Forbidden:           http.StatusForbidden,
	core.HumanOnly:           http.StatusForbidden,
	core.NotFound:            http.StatusNotFound,
	core.VersionConflict:     http.StatusConflict,
	core.NeedsSecondApproval: http.StatusConflict,
	core.BookArchived:        http.StatusConflict,
	core.RuleViolation:       http.StatusUnprocessableEntity,
	core.RateLimited:         http.StatusTooManyRequests,
}

func classify(err error) (int, problem) {
	details := map[string]any{}
	switch {
	case errors.Is(err, errMethod):
		return http.StatusMethodNotAllowed, problem{core.InvalidRequest, errMethod.Error(), details}
	case errors.Is(err, errUnavailable):
		return http.StatusServiceUnavailable, problem{core.Internal, errUnavailable.Error(), details}
	case errors.Is(err, errTooLarge):
		details["fields"] = []string{"body"}
		return http.StatusRequestEntityTooLarge, problem{core.InvalidRequest, errTooLarge.Error(), details}
	}

	var domain *core.Error
	if errors.As(err, &domain) && domain != nil {
		status, ok := statusByCode[domain.Code]
		if ok && publicDetails(domain, details) {
			return status, problem{domain.Code, strings.ReplaceAll(string(domain.Code), "_", " "), details}
		}
	}
	return http.StatusInternalServerError, problem{core.Internal, "internal error", map[string]any{}}
}

// An incomplete domain error is a programming error. Never send null in
// place of required validation fields or a conflict's current entity.
func publicDetails(domain *core.Error, details map[string]any) bool {
	switch domain.Code {
	case core.InvalidRequest:
		details["fields"] = domain.Fields
		return len(domain.Fields) > 0
	case core.VersionConflict:
		details["current"] = domain.Current
		return domain.Current != nil
	case core.RuleViolation:
		details["rule"] = domain.Rule
		return domain.Rule != ""
	}
	return true
}

func writeError(w http.ResponseWriter, req *http.Request, err error) {
	status, p := classify(err)
	if status == http.StatusInternalServerError {
		diagnostic.Failure(Logger(req), "handle request", err)
	}
	writeResult(w, req, Result{Status: status, Body: map[string]problem{"error": p}})
}

func writeResult(w http.ResponseWriter, req *http.Request, result Result) {
	if result.Status == 0 {
		result.Status = http.StatusOK
	}
	var body []byte
	if result.Status != http.StatusNoContent {
		b, err := json.Marshal(result.Body)
		if err != nil {
			writeError(w, req, err)
			return
		}
		body = b
		w.Header().Set("Content-Type", "application/json")
	}
	for key, values := range result.Header {
		if !strings.EqualFold(key, requestIDHeader) {
			w.Header()[http.CanonicalHeaderKey(key)] = values
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(result.Status)
	if req.Method != http.MethodHead && len(body) > 0 {
		if _, err := w.Write(body); err != nil {
			diagnostic.Failure(Logger(req), "write response", err)
		}
	}
}
