package main

import (
	"bytes"
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func TestCleanupRetriesAndStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	var log bytes.Buffer
	calls := 0
	cleanup(ctx, diagnostic.New(&log, 0, "", ""), func(attempt context.Context) (int64, error) {
		if _, ok := attempt.Deadline(); !ok {
			t.Fatal("unbounded cleanup")
		}
		calls++
		if calls == 2 {
			cancel()
			return 1, nil
		}
		return 0, diagnostic.At("storage", "purge tombstones", fs.ErrInvalid)
	}, time.Millisecond)
	if calls != 2 || !strings.Contains(log.String(), `"steps":["purge expired data","purge tombstones"]`) || !strings.Contains(log.String(), `"reason":"invalid argument"`) {
		t.Fatalf("calls=%d log=%s", calls, &log)
	}
}
