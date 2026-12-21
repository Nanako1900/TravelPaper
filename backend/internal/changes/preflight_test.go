package changes_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestPreflightUploadsDiscardsClosedAppliedAndHeldEdits(t *testing.T) {
	for _, held := range []bool{false, true} {
		f, req := aiFixture()
		req.Actor.Connection.HoldChanges = held
		prior := success(t, f, req, addItems(1)[0])
		before := f.Image
		req.IdempotencyKey = "photo"
		commands := append(addItems(1), changes.Command{Name: "addPhoto"})
		saved := 0
		f.Engine.Register("addPhoto", changes.Policy{History: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
			saved++
			_, err := ed.Create("attachment", "", core.Data{"role": "photo"}, "")
			return changes.Result{}, err
		})
		checked := 0
		check := func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
			checked++
			if _, ok := ed.Get("item", commands[0].Target); !ok || c.Name != "addPhoto" {
				t.Fatal("preflight did not simulate earlier commands")
			}
			_, err := ed.Create("attachment", "", core.Data{"role": "photo"}, "")
			return changes.Result{}, err
		}
		verify := f.Engine.UploadPreflight(req, commands, "示例之旅", check)
		err := verify(t.Context())
		if err != nil || checked != 1 || saved != 0 || !reflect.DeepEqual(before, f.Image) {
			t.Fatalf("preview leaked edits, snapshots or group state (held=%v): %v", held, err)
		}
		if !reflect.DeepEqual(f.Delta, &state.Delta{}) || f.Last.Grant == nil || f.Last.Grant.ID != req.Actor.AIConnectionID ||
			f.Last.Grant.Hold != held || f.Last.Replay != nil {
			t.Fatal("preview skipped grant check or persisted a memo")
		}
		result, err := f.Engine.ApplyChanges(t.Context(), req, commands, "示例之旅")
		if err != nil || saved != 1 || checked != 1 || result.GroupID != prior.GroupID || !f.Image.Groups[prior.GroupID].Closed {
			t.Fatalf("preview replaced the real handler or changed the append boundary: %v", err)
		}
	}
}

// Simulate a connection revoked after the authenticated request was built.
// The real repository checks both saves and rejected previews.
type revokedGrant struct{ *testkit.Fixture }

func (r revokedGrant) Run(ctx context.Context, s state.Scope, fn func(*state.Image) (*state.Delta, error)) error {
	return r.Fixture.Run(ctx, s, func(img *state.Image) (*state.Delta, error) {
		d, err := fn(img)
		if s.Grant != nil && (err != nil || d != nil) {
			return nil, &core.Error{Code: core.Forbidden}
		}
		return d, err
	})
}

func TestPreflightUploadsCannotBypassRevokedGrantOrPolicy(t *testing.T) {
	f, req := aiFixture()
	e := changes.NewWithRepository(revokedGrant{f})
	check := func(*changes.Editor, changes.Command) (changes.Result, error) { return changes.Result{}, nil }
	e.Register("uploadAttachment", changes.Policy{}, check)
	e.Register("addPhoto", changes.Policy{HumanOnly: true}, check)
	ops := []changes.Command{{Name: "uploadAttachment"}}
	verify := func(handler changes.Handler) error {
		probe := e.UploadPreflight(req, ops, "", handler)
		return probe(t.Context())
	}
	_ = expect(t, verify(check), core.Forbidden, "")
	conflict := verify(func(*changes.Editor, changes.Command) (changes.Result, error) {
		return changes.Result{}, &core.Error{Code: core.VersionConflict, Current: core.Data{"title": "雾川"}}
	})
	if p := expect(t, conflict, core.Forbidden, ""); p.Current != nil {
		t.Fatal("revoked connection saw a rejected preview")
	}
	_ = expect(t, verify(nil), core.InvalidRequest, "")
	ops[0].Name = "addPhoto"
	_ = expect(t, verify(check), core.HumanOnly, "")
	ops[0].Name = "unknown"
	_ = expect(t, verify(check), core.InvalidRequest, "")
}
