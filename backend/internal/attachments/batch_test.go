package attachments

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/fetch"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func inlinePhoto(t *testing.T, date string) Upload {
	t.Helper()
	in := picture(t)
	in.Target, in.Photo = target("day", date), credit()
	return in
}

func TestInlinePhotoBatchVerifiesDuplicatesAndKeepsOnlyAdoptedObjects(t *testing.T) {
	for _, held := range []bool{false, true} {
		s, r := fakeService()
		req := mcpWriter(r.f)
		req.Actor.Connection.HoldChanges = held
		ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
		photos := map[int]Upload{0: inlinePhoto(t, firstDay), 1: inlinePhoto(t, "2026-12-02")}
		res, err := s.ApplyWithPhotos(t.Context(), req, ops, "示例之旅", photos)
		if err != nil || !core.ValidID(res.GroupID) || len(r.data) != 1 || len(r.reserved) != 0 || !slices.Equal(r.events, []string{"stage", "put", "get", "finish"}) {
			t.Fatalf("duplicate or missing object: held=%t events=%v err=%v", held, r.events, err)
		}
		if ops[0].ObjectKey != "" || ops[1].Input != nil {
			t.Fatal("mutated caller commands")
		}
		group := r.f.Image.Groups[res.GroupID]
		if held {
			if res.Status != 202 || len(group.Pending) != 2 || len(group.Ops) != 0 || len(r.f.Image.Records) != 2 {
				t.Fatal("partial application during review")
			}
			apply(t, r.f, r.f.Request(), changes.Command{Name: "confirmChangeSet", Target: res.GroupID})
			group = r.f.Image.Groups[res.GroupID]
		}
		if len(group.Ops) != 2 {
			t.Fatal("expected one change set with two photos")
		}
		for i, op := range group.Ops {
			row := r.f.Image.Records[op.After.Key]
			if row.Data["role"] != "photo" || core.Object(row.Data["target"]).String("id") != photos[i].Target.String("id") || r.data[row.Data.String("_object")] == nil {
				t.Fatal("photo not attached to its requested day")
			}
		}
	}
}

func TestInlineBatchReleasesStagedFilesOnLateFailureOrRevocation(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		s, r := fakeService()
		req := mcpWriter(r.f)
		want := &core.Error{Code: core.NotFound}
		if revoke {
			r.afterPut = func() { req.Actor.Connection.Write = false }
			want = &core.Error{Code: core.Forbidden}
		}
		ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
		photos := map[int]Upload{0: inlinePhoto(t, firstDay), 1: inlinePhoto(t, "2026-12-04")}
		_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", photos)
		fail(t, err, want)
		if len(r.data) != 0 || len(r.reserved) != 0 || len(r.f.Image.Groups) != 0 || len(r.f.Image.Records) != 2 || !slices.Equal(r.events, []string{"stage", "put", "finish", "delete"}) {
			t.Fatalf("late failure left files or business writes: %v", r.events)
		}
	}
}

func TestPhotoBatchRejectsAmbiguousUnmappedOrExcessInputsBeforeIO(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	s.remote = func(context.Context, string) ([]byte, string, error) {
		t.Fatal("batch fetched remote URL")
		return nil, "", nil
	}
	in := inlinePhoto(t, firstDay)
	cmd := changes.Command{Name: "addPhoto"}
	ops := []changes.Command{cmd}
	check := func(commands []changes.Command, data map[int]Upload, field string) {
		t.Helper()
		_, err := s.ApplyWithPhotos(t.Context(), req, commands, "", data)
		fail(t, err, core.Invalid(field))
	}
	remote := in
	remote.Remote = remote.Photo.String("source_url")
	check(ops, map[int]Upload{0: remote}, "source_url")
	remote.Data = nil
	check(ops, map[int]Upload{0: remote, 1: remote}, "ops")
	empty := in
	empty.Data = nil
	check(ops, map[int]Upload{0: empty}, "data_base64")
	check(ops, map[int]Upload{1: in}, "ops")
	check(ops, map[int]Upload{0: in, 1: in}, "ops")
	check([]changes.Command{{Name: "uploadAttachment"}}, map[int]Upload{0: in}, "ops")
	excess := make(map[int]Upload)
	for i := range 17 {
		excess[i] = in
	}
	check(slices.Repeat(ops, 17), excess, "ops")
	req.Actor.Connection.Write = false
	_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", map[int]Upload{0: remote})
	fail(t, err, &core.Error{Code: core.Forbidden})
	req.Actor.Connection.Write = true
	for range cap(s.uploads) {
		s.uploads <- struct{}{}
	}
	_, err = s.ApplyWithPhotos(t.Context(), req, ops, "", map[int]Upload{0: in})
	fail(t, err, &core.Error{Code: core.RateLimited})
	_, err = s.ApplyWithPhotos(t.Context(), req, ops, "", map[int]Upload{0: remote})
	fail(t, err, &core.Error{Code: core.RateLimited})
	if len(r.events) != 0 || len(r.f.Image.Groups) != 0 {
		t.Fatal("invalid input touched storage")
	}
}

func TestBatchRejectsNeedForUnknownUpload(t *testing.T) {
	s, r := fakeService()
	_, err := s.commitUploads(t.Context(), mcpWriter(r.f), nil, func() (changes.Result, error) {
		return changes.Result{}, &changes.NeedObject{Key: core.NewID(), UploadKey: core.NewID()}
	})
	if !errors.Is(err, fs.ErrInvalid) || len(r.events) != 0 {
		t.Fatal("unknown upload must not touch storage")
	}
}

func remotePhoto(t *testing.T, dst core.Data) Upload {
	t.Helper()
	in := inlinePhoto(t, firstDay)
	in.Target, in.Data, in.Remote = dst, nil, in.Photo.String("source_url")
	return in
}

func newPhotoTarget(s *Service, kind string) changes.Command {
	s.engine.Register("newStop", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		item, err := ed.Create("item", c.ReservedID, c.Input, "")
		return changes.Result{Body: ed.Render(item)}, err
	})
	return changes.Command{Name: "newStop", ReservedID: core.NewID(), Input: core.Data{"type": kind, "title": "雾川", "date": firstDay}}
}

func TestRemoteBatchTargetsANewItemWithoutHoldingBookLockOrPublishingEarly(t *testing.T) {
	for _, held := range []bool{false, true} {
		s, r := fakeService()
		req := mcpWriter(r.f)
		req.Actor.Connection.HoldChanges = held
		item := newPhotoTarget(s, "sight")
		ops := []changes.Command{item, {Name: "addPhoto"}, {Name: "addPhoto"}}
		photos := map[int]Upload{1: remotePhoto(t, target("item", item.ReservedID)), 2: inlinePhoto(t, firstDay)}
		fetches := 0
		s.remote = func(ctx context.Context, raw string) ([]byte, string, error) {
			fetches++
			if raw != photos[1].Remote || r.f.Last.Grant == nil || r.f.Last.Grant.ID != req.Actor.AIConnectionID || len(r.events) != 0 {
				t.Fatal("unexpected source, missing permission recheck or early storage")
			}
			// A second read must see the old image and acquire the same lock.
			done := make(chan error, 1)
			go func() {
				done <- s.engine.Read(ctx, req.Actor, req.BookID, func(v *changes.View) error {
					if _, found := v.Get("item", item.ReservedID); found || len(v.List("attachment")) != 0 {
						return fs.ErrInvalid
					}
					return nil
				})
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal("preview persisted a partial batch", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("network I/O blocked a concurrent book reader")
			}
			return photos[2].Data, "image/png", nil
		}
		res, err := s.ApplyWithPhotos(t.Context(), req, ops, "示例之旅", photos)
		if err != nil || fetches != 1 || len(r.data) != 1 || len(r.reserved) != 0 || len(r.f.Image.Groups) != 1 || len(r.f.Image.Snapshots) != 1 {
			t.Fatalf("unexpected remote, object or change count (held=%v): %v", held, err)
		}
		g := r.f.Image.Groups[res.GroupID]
		if held {
			if res.Status != 202 || len(g.Pending) != 3 || len(g.Ops) != 0 || len(r.f.Image.Records) != 2 {
				t.Fatal("held batch published or omitted operations")
			}
			apply(t, r.f, r.f.Request(), changes.Command{Name: "confirmChangeSet", Target: res.GroupID})
			g = r.f.Image.Groups[res.GroupID]
		} else if res.Status != 200 {
			t.Fatal("unexpected batch status")
		}
		if len(g.Ops) != 3 || g.Ops[0].After.ID != item.ReservedID || !g.Closed || len(r.f.Image.Records) != 5 {
			t.Fatal("mixed batch lost item, order or group boundary")
		}
		for i, op := range g.Ops[1:] {
			row := r.f.Image.Records[op.After.Key]
			if data := row.Data; data["role"] != "photo" || core.Object(data["target"]).String("id") != photos[i+1].Target.String("id") || r.data[data.String("_object")] == nil {
				t.Fatal("wrong remote or inline target")
			}
		}
	}
}

func TestRemoteBatchPreflightsEveryTargetAndPolicyBeforeFetching(t *testing.T) {
	for _, fault := range []string{"ungranted", "archived", "member", "private", "missing", "late", "origin", "limit", "unknown", "summary", "url", "scheme", "remote own"} {
		t.Run(fault, func(t *testing.T) {
			s, r := fakeService()
			req := mcpWriter(r.f)
			first := remotePhoto(t, target("book", req.BookID))
			second := remotePhoto(t, target("day", firstDay))
			ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
			photos := map[int]Upload{0: first}
			summary := ""
			want := missing()
			switch fault {
			case "ungranted":
				req.Actor.Connection.BookIDs = nil
			case "archived":
				req.IdempotencyKey = "photo"
				r.f.Image.Records[core.Key{Kind: "book", ID: req.BookID}].Data["archived"] = true
				want = &core.Error{Code: core.BookArchived}
			case "member":
				r.f.Image.Records[core.Key{Kind: "member", ID: r.f.Actor.MemberID}].Data["status"] = "removed"
			case "private":
				hidden := r.f.Seed("item", "", core.Data{"type": "sight"})
				hidden.PrivateTo = core.NewID()
				r.f.Image.Records[hidden.Key] = hidden
				second.Target = target("item", hidden.ID)
			case "missing":
				second.Target = target("item", core.NewID())
			case "late":
				later := newPhotoTarget(s, "sight")
				second.Target = target("item", later.ReservedID)
				ops = append(ops, later)
			case "origin":
				early := newPhotoTarget(s, "stay")
				ops = []changes.Command{early, ops[1]}
				delete(photos, 0)
				second.Target = target("item", early.ReservedID)
				second.Photo["origin"] = "ai_generated"
				want = core.Rule("photo_origin_restricted")
			case "limit":
				ops = slices.Repeat(ops[:1], maxPhotos+1)
				for index := range ops {
					photos[index] = second
				}
				want = core.Rule("photo_limit")
			case "unknown":
				ops = append(ops, changes.Command{Name: "unknown"})
				want = core.Invalid("ops")
			case "summary":
				summary = " "
				want = core.Invalid("summary")
			case "url":
				second.Remote += "/2"
				want = core.Invalid("source_url")
			case "remote own":
				second.Photo["origin"] = "own"
				want = core.Invalid("source_url")
			case "scheme":
				second.Remote = "http://example.invalid/"
				second.Photo["source_url"] = second.Remote
				want = core.Invalid("photo")
			}
			photos[1] = second
			s.remote = func(context.Context, string) ([]byte, string, error) {
				t.Fatal("invalid batch reached the network")
				return nil, "", nil
			}
			_, err := s.ApplyWithPhotos(t.Context(), req, ops, summary, photos)
			fail(t, err, want)
			if len(r.events)+len(r.f.Image.Groups)+len(r.f.Image.Snapshots) != 0 {
				t.Fatal("failed preflight touched storage or history")
			}
		})
	}
}

func TestRemoteBatchRejectsDownloadFailuresAndRacesWithoutPartialWrites(t *testing.T) {
	for _, fault := range []string{"oversize", "type", "invalid", "revoked", "removed", "late_store_failure"} {
		t.Run(fault, func(t *testing.T) {
			s, r := fakeService()
			req := mcpWriter(r.f)
			item := r.f.Seed("item", "", core.Data{"type": "sight"})
			ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
			photos := map[int]Upload{0: inlinePhoto(t, firstDay), 1: remotePhoto(t, target("item", item.ID))}
			s.remote = func(context.Context, string) ([]byte, string, error) {
				switch fault {
				case "oversize":
					return nil, "", fetch.ErrTooLarge
				case "type":
					return photos[0].Data, "image/jpeg", nil
				case "invalid":
					return []byte("invalid"), "application/octet-stream", nil
				case "revoked":
					req.Actor.Connection.Write = false
				case "removed":
					delete(r.f.Image.Records, item.Key)
				case "late_store_failure":
					r.getErr = fs.ErrPermission
				}
				return photos[0].Data, "image/png", nil
			}
			_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", photos)
			op, indexed := errors.AsType[*changes.OperationError](err)
			if fault == "revoked" {
				if indexed {
					t.Fatal("a grant failure belongs to the whole batch")
				}
			} else if !indexed || op.Index != 1 {
				t.Fatal("lost the second photo's index on download, processing or storage failure")
			}
			switch fault {
			case "oversize":
				if !errors.Is(err, core.ErrTooLarge) {
					t.Fatal("missing file size limit", err)
				}
			case "type":
				fail(t, err, core.Invalid("mime"))
			case "invalid":
				fail(t, err, core.Invalid("file"))
			case "revoked":
				fail(t, err, &core.Error{Code: core.Forbidden})
			case "removed":
				fail(t, err, missing())
			case "late_store_failure":
				if !errors.Is(err, fs.ErrPermission) || !slices.Equal(r.events, []string{"stage", "put", "get", "finish", "delete"}) {
					t.Fatal("lost storage failure or missed staged-object cleanup", r.events)
				}
			}
			if len(r.data)+len(r.reserved)+len(r.f.Image.Groups)+len(r.f.Image.Snapshots) != 0 {
				t.Fatal("failed application leaked data or reservations")
			}
		})
	}
}

func TestRemoteBatchChecksMembershipAgainBeforeSecondDownload(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	first := remotePhoto(t, target("book", req.BookID))
	second := remotePhoto(t, target("day", firstDay))
	ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
	downloads := 0
	s.remote = func(context.Context, string) ([]byte, string, error) {
		downloads++
		r.f.Image.Records[core.Key{Kind: "member", ID: req.Actor.MemberID}].Data["status"] = "removed"
		return picture(t).Data, "image/png", nil
	}
	_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", map[int]Upload{0: first, 1: second})
	fail(t, err, missing())
	if downloads != 1 || len(r.events)+len(r.f.Image.Groups)+len(r.f.Image.Snapshots) != 0 {
		t.Fatal("fetched another file after losing access or persisted a partial edit")
	}
}

func TestRemoteAndInlinePhotosSharePackedByteBudget(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
	photos := map[int]Upload{0: inlinePhoto(t, firstDay), 1: remotePhoto(t, target("book", req.BookID))}
	s.remote = func(context.Context, string) ([]byte, string, error) { return photos[0].Data, "image/png", nil }
	prepare := func(budget int) (map[string]preparedUpload, error) {
		t.Helper()
		commands, err := s.photoCommands(req, ops, photos)
		if err != nil {
			t.Fatal(err)
		}
		return s.preparePhotos(t.Context(), req, commands, "", photos, budget)
	}
	initial, err := prepare(1 << 20)
	if err != nil || len(initial) != 2 {
		t.Fatal("missing upload", err)
	}
	size := 0
	for _, file := range initial {
		size += len(file.raw)
	}
	if _, err = prepare(size); err != nil {
		t.Fatal("rejected exact packed size", err)
	}
	if _, err = prepare(size - 1); !errors.Is(err, core.ErrTooLarge) || len(r.events)+len(r.f.Image.Groups) != 0 {
		t.Fatal("did not enforce the combined byte limit before staging", err)
	}
	if op, ok := errors.AsType[*changes.OperationError](err); !ok || op.Index != 1 {
		t.Fatal("expected the first photo exceeding the packed limit")
	}
}

func TestRemoteCandidatePhotoChecksTheParentInsideTheBatch(t *testing.T) {
	for _, fault := range []string{"none", "unrelated", "generated"} {
		t.Run(fault, func(t *testing.T) {
			s, r := fakeService()
			item := newPhotoTarget(s, "stay")
			id := core.NewID()
			item.Input["candidates"] = []core.Data{{"id": id, "name": "雾川"}, {"id": core.NewID(), "name": "星原"}}
			if fault == "unrelated" {
				id = core.NewID()
			}
			upload := remotePhoto(t, target("candidate", id))
			if fault == "generated" {
				upload.Photo["origin"] = "ai_generated"
			}
			downloads := 0
			s.remote = func(context.Context, string) ([]byte, string, error) {
				downloads++
				return picture(t).Data, "image/png", nil
			}
			res, err := s.ApplyWithPhotos(t.Context(), mcpWriter(r.f), []changes.Command{item, {Name: "addPhoto"}}, "", map[int]Upload{1: upload})
			if fault == "none" {
				if err != nil || downloads != 1 || len(r.f.Image.Groups[res.GroupID].Ops) != 2 ||
					!matches(r.f.Image.Groups[res.GroupID].Ops[1].After, "candidate", id) {
					t.Fatal("new candidate did not receive its photo", err)
				}
				return
			}
			if fault == "generated" {
				fail(t, err, core.Rule("photo_origin_restricted"))
			} else {
				fail(t, err, missing())
			}
			if downloads+len(r.events)+len(r.f.Image.Groups) != 0 {
				t.Fatal("unauthorized photo fetched or published")
			}
		})
	}
}

func TestRemoteBatchRechecksGrantWithoutReplayingUnchangedBook(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	const work = 500 - MaxBatchPhotos
	calls, downloads := 0, 0
	s.engine.Register("probe", changes.Policy{}, func(*changes.Editor, changes.Command) (changes.Result, error) {
		calls++
		return changes.Result{}, nil
	})
	ops := slices.Repeat([]changes.Command{{Name: "probe"}}, work)
	photos := map[int]Upload{}
	days := []string{firstDay, "2026-12-02", "2026-12-03"}
	for i := range MaxBatchPhotos {
		photos[len(ops)] = remotePhoto(t, target("day", days[i%len(days)]))
		ops = append(ops, changes.Command{Name: "addPhoto"})
	}
	raw := picture(t).Data
	s.remote = func(context.Context, string) ([]byte, string, error) {
		downloads++
		if r.f.Last.Grant == nil || r.f.Last.Grant.ID != req.Actor.AIConnectionID {
			t.Fatal("missing current grant")
		}
		if downloads == MaxBatchPhotos {
			// Stop before the real commit so this counts previews only.
			return nil, "", fetch.ErrTooLarge
		}
		return raw, "image/png", nil
	}
	_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", photos)
	t.Logf("ops=%d downloads=%d non-photo handler calls=%d", len(ops), downloads, calls)
	if !errors.Is(err, core.ErrTooLarge) || calls != work || downloads != MaxBatchPhotos || r.f.Last.History || len(r.events) != 0 {
		t.Fatal("repeated command execution, reloaded history or unexpected commit", err)
	}
}

func TestRemoteBatchRechecksAChangedTargetBeforeAnotherDownload(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	item := r.f.Seed("item", "", core.Data{"title": "星原", "type": "meal"})
	second := remotePhoto(t, target("item", item.ID))
	second.Photo["origin"] = "ai_generated"
	photos := map[int]Upload{0: remotePhoto(t, target("book", req.BookID)), 1: second}
	downloads := 0
	s.remote = func(context.Context, string) ([]byte, string, error) {
		downloads++
		item.Version++
		item.Data["type"] = "stay"
		r.f.Image.Records[item.Key] = item
		return picture(t).Data, "image/png", nil
	}
	_, err := s.ApplyWithPhotos(t.Context(), req, []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}, "", photos)
	fail(t, err, core.Rule("photo_origin_restricted"))
	if downloads != 1 || len(r.events)+len(r.f.Image.Groups) != 0 {
		t.Fatal("stale target authorized another request")
	}
}
