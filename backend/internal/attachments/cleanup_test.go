package attachments

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
)

type delayedRelease struct {
	object.Registry
	released int
}

func (r *delayedRelease) Finish(ctx context.Context, _ string, _ func(context.Context, string) error) error {
	select {
	case <-time.After(11 * time.Second):
		r.released++
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestReservationCleanupSharesOneDeadlineEvenWhenDisconnected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _ := fakeService()
		slow := &delayedRelease{}
		s.registry = slow
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		start := time.Now()
		s.finish(ctx, []string{"one", "two", "three"})
		if slow.released != 1 || time.Since(start) != 20*time.Second {
			t.Fatal("cleanup cancelled by client or reset the timer for each file")
		}
	})
}

func TestCommitUploadsStopsBeforeRetryWhenProcessingTimeRunsOut(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	in := inlinePhoto(t, firstDay)
	cmd, err := s.uploadCommand(req, true, in)
	if err != nil {
		t.Fatal(err)
	}
	upload, err := s.prepare(ctx, cmd, in)
	if err != nil {
		t.Fatal(err)
	}
	key := upload.cmd.ObjectKey
	r.afterPut = cancel
	var calls int
	_, err = s.commitUploads(ctx, req, map[string]preparedUpload{key: upload}, func() (changes.Result, error) {
		calls++
		if calls > 1 {
			t.Fatal("retried an expired write")
		}
		return changes.Result{}, &changes.NeedObject{UploadKey: key, Key: key}
	})
	if !errors.Is(err, context.Canceled) || calls != 1 || len(r.data) != 0 || len(r.reserved) != 0 {
		t.Fatalf("staging leak or wrong error: %v events %v", err, r.events)
	}
}
