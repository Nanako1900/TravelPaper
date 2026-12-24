package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

var (
	errMethod = errors.New("method not allowed")
	// ErrUnavailable also maps temporary MCP processing timeouts to the public error.
	ErrUnavailable = errors.New("service unavailable")
	errTooLarge    = core.ErrTooLarge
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
	"feedback_gone":          http.StatusGone,
	core.VersionConflict:     http.StatusConflict,
	core.NeedsSecondApproval: http.StatusConflict,
	core.BookArchived:        http.StatusConflict,
	core.TransferAlreadySent: http.StatusUnprocessableEntity,
	core.RuleViolation:       http.StatusUnprocessableEntity,
	core.RateLimited:         http.StatusTooManyRequests,

	"album_busy":               http.StatusTooManyRequests,
	"upload_in_progress":       http.StatusTooManyRequests,
	"download_limit":           http.StatusTooManyRequests,
	"checksum_mismatch":        http.StatusUnprocessableEntity,
	"upload_reservation_limit": http.StatusConflict,
	"unsupported_album_file":   http.StatusUnprocessableEntity,
	"video_not_supported":      http.StatusUnprocessableEntity,
	"preview_not_ready":        http.StatusConflict,
	"download_in_progress":     http.StatusConflict,
}

func classify(err error) (int, problem) {
	details := map[string]any{}
	var large *http.MaxBytesError
	switch {
	case errors.Is(err, errMethod):
		return http.StatusMethodNotAllowed, problem{"method_not_allowed", errMethod.Error(), details}
	case errors.Is(err, ErrUnavailable), errors.Is(err, core.ErrStorageUnavailable):
		return http.StatusServiceUnavailable, problem{"unavailable", ErrUnavailable.Error(), details}
	case errors.Is(err, errTooLarge), errors.As(err, &large):
		details["fields"] = []string{"body"}
		return http.StatusRequestEntityTooLarge, problem{"payload_too_large", errTooLarge.Error(), details}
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
		return validFields(domain.Fields)
	case core.VersionConflict, core.TransferAlreadySent:
		// Check the actual wire value. A non-nil interface can encode as
		// null, and a custom marshaler must not be called a second time.
		raw, err := json.Marshal(domain.Current)
		if err != nil || !versionedObject(raw) {
			return false
		}
		details["current"] = json.RawMessage(raw)
	case core.RuleViolation:
		details["rule"] = domain.Rule
		return core.ValidRule(domain.Rule)
	}
	return true
}

func validFields(fields []string) bool {
	if len(fields) == 0 || len(fields) > 128 {
		return false
	}
	seen := make(map[string]bool, len(fields))
	for _, field := range fields {
		if seen[field] || field == "" || !utf8.ValidString(field) || utf8.RuneCountInString(field) > 128 {
			return false
		}
		seen[field] = true
	}
	return true
}

func versionedObject(raw []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	var version *int64
	return json.Unmarshal(fields["version"], &version) == nil &&
		version != nil && *version >= 0 && *version <= 999999999999999
}

// PublicError returns the same sanitized fields to REST and MCP clients.
func PublicError(err error) (int, core.Data) {
	status, p := classify(err)
	return status, core.Data{"code": p.Code, "message": p.Message, "details": p.Details}
}

// WriteError sends the same public error envelope as a JSON endpoint. Raw
// handlers must call it before writing any response status or data.
func WriteError(w http.ResponseWriter, req *http.Request, err error) {
	status, p := classify(err)
	switch p.Code {
	case core.RateLimited:
		if delay, ok := errors.AsType[interface {
			error
			RetryAfter() string
		}](err); ok {
			w.Header().Set("Retry-After", delay.RetryAfter())
		}
		if errors.Is(err, core.ErrFileBusy) {
			w.Header().Set("Retry-After", "5")
		}
	case "album_busy", "upload_in_progress":
		w.Header().Set("Retry-After", "5")
	case "unavailable":
		if errors.Is(err, core.ErrStorageUnavailable) {
			w.Header().Set("Retry-After", "30")
		}
	case "download_limit":
		w.Header().Set("Retry-After", "30")
	}
	if status == http.StatusInternalServerError {
		diagnostic.Failure(Logger(req), "handle request", err)
	}
	writeResult(w, req, Result{Status: status, Body: core.Data{"error": p}})
}

func writeResult(w http.ResponseWriter, req *http.Request, result Result) {
	if result.Status == 0 {
		result.Status = http.StatusOK
	}
	var body []byte
	if result.Status != http.StatusNoContent && (result.Status != http.StatusFound || result.Body != nil) {
		b, err := json.Marshal(result.Body)
		if err != nil {
			WriteError(w, req, diagnostic.At("server", "encode response", err))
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
	if w.Header().Get("Cache-Control") != "private, no-store" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(result.Status)
	if req.Method != http.MethodHead && len(body) > 0 {
		if _, err := w.Write(body); err != nil {
			diagnostic.Failure(Logger(req), "write response", diagnostic.At("server", "write response", err))
		}
	}
}
