package changes

import (
	"context"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// ShareExpired uses the absolute expiry agreed when the link was saved.
// Invalid stored deadlines fail closed, including on subsequent edits.
func ShareExpired(data core.Data, now time.Time) bool {
	if data["expires_at"] == nil {
		return false
	}
	until, err := time.Parse(time.RFC3339Nano, data.String("expires_at"))
	return err != nil || !now.Before(until)
}

// ReadShared authorizes the anonymous projection only. A lookup selects a
// candidate book. Recheck its grant in the same read snapshot as the content
// so a rotation between those two reads cannot authorize the old URL.
// Admission runs after the indexed lookup, before loading any book records.
func (e *Engine) ReadShared(ctx context.Context, digest string, admit func(string, core.Data) error, project func(*View, core.Data) error) error {
	if digest == "" {
		return &core.Error{Code: core.NotFound}
	}
	link, err := e.db.ShareBook(ctx, digest)
	if err != nil {
		return diagnostic.At("changes", "find share", err)
	}
	id := link.BookID
	if ShareExpired(link.Grant, link.AsOf) {
		return &core.Error{Code: core.NotFound}
	}
	if admit != nil {
		if err = admit(id, link.Grant); err != nil {
			return err
		}
	}
	err = e.db.Run(ctx, state.Scope{BookID: id, Clock: e.timeNow}, func(img *state.Image) (*state.Delta, error) {
		v := &View{BookID: id, Actor: core.Actor{Via: core.Share}, Now: img.AsOf, engine: e, image: img}
		_, live := v.Get("book", id)
		grant, ok := v.Get("share", id)
		if !live || !ok || !grant.Data.Bool("enabled") || grant.Data.String("_digest") != digest || ShareExpired(grant.Data, v.Now) {
			return nil, &core.Error{Code: core.NotFound}
		}
		return nil, project(v, grant.Data)
	})
	return diagnostic.At("changes", "read shared book", err)
}
