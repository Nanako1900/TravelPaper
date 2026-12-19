package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestOversizeFileUsesRequestLimitEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	WriteError(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil), fmt.Errorf("file: %w", core.ErrTooLarge))
	checkJSON(t, w, 413, tooLarge)
}
