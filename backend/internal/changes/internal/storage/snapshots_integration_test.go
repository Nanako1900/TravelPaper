//go:build integration

package storage

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (f fixture) snapshot(kind string, records ...core.Record) *state.Snapshot {
	s := &state.Snapshot{ID: core.NewID(), BookID: f.BookID, Kind: kind, MemberID: f.member,
		CreatedAt: f.Now, Day: f.Now.Add(9 * time.Hour).Format(time.DateOnly), Records: make(map[core.Key]core.Record)}
	for _, r := range records {
		s.Records[r.Key] = r
	}
	if kind == "manual" {
		name := "示例之旅"
		s.Name = &name
	}
	return s
}

func wantSnapshot(t *testing.T, got, want *state.Snapshot, body bool) {
	t.Helper()
	if got == nil || got.Seq <= 0 {
		t.Fatal("missing snapshot or database sequence")
	}
	expected := *want
	expected.Seq = got.Seq
	if !body {
		expected.Records = nil
	}
	if !reflect.DeepEqual(got, &expected) {
		t.Fatalf("wrong %s snapshot metadata, body or integer precision", want.Kind)
	}
}

func TestSnapshotScopesUseSequenceAndPreserveExactRecordImages(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	f.Now = time.Date(2026, 12, 1, 22, 30, 0, 123000, time.UTC)
	item := f.record("item", "", core.Data{"title": "雾川", "estimate": core.Data{
		"min": json.Number("9007199254740993"), "max": json.Number("9223372036854775807")}})
	item.DeletedAt, item.PrivateTo = &f.Now, f.UserID
	day := f.record("day", "2026-12-02", core.Data{"city": "星原"})
	daily, manual := f.snapshot("auto_daily"), f.snapshot("manual", day)
	daily.MemberID = ""
	first, latest := f.snapshot("final", day), f.snapshot("final", item, day)
	// Opposite ID order at exactly the same timestamp, with a later manual save.
	first.ID, latest.ID = latest.ID, first.ID
	all := []*state.Snapshot{daily, first, latest, manual}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{AddSnapshots: all}))
	img := read(t, repo, f.Scope)
	if len(img.Snapshots) != 1 {
		t.Fatal("ordinary read loaded more than the latest final")
	}
	wantSnapshot(t, img.Snapshots[latest.ID], latest, true)
	testdb.Require(t, repo.Run(t.Context(), f.Scope, func(i *state.Image) (*state.Delta, error) {
		if len(i.Snapshots) != len(all) {
			t.Fatal("writer missing retention metadata")
		}
		for _, s := range all {
			wantSnapshot(t, i.Snapshots[s.ID], s, s == latest)
		}
		return nil, nil
	}))
	f.Snapshots = true
	img = read(t, repo, f.Scope)
	var seq int64
	for _, s := range all {
		got := img.Snapshots[s.ID]
		wantSnapshot(t, got, s, true)
		if got.Seq <= seq {
			t.Fatal("snapshot order diverged from insertion order")
		}
		seq = got.Seq
	}
}

func TestSnapshotPredecessorAndClosedGroupSurviveRollbackAndRetention(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	g := f.group()
	g.Via, g.ConnectionID = core.MCP, core.NewID()
	pre := f.snapshot("auto_ai")
	pre.GroupID, g.PreSnapshotID = g.ID, pre.ID
	d := &state.Delta{Groups: []*state.Group{g}, AddSnapshots: []*state.Snapshot{pre}}
	testdb.Require(t, write(t, repo, f.Scope, d))
	f.History = true
	if img := read(t, repo, f.Scope); len(img.Snapshots) != 0 || !reflect.DeepEqual(img.Groups[g.ID], g) {
		t.Fatal("history could not resolve the pre-snapshot separately from the documents")
	}
	g.Closed = true
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}}))
	f.Snapshots, f.Replay = true, fingerprint()
	before := read(t, repo, f.Scope)
	wantSnapshot(t, before.Snapshots[pre.ID], pre, true)
	if !reflect.DeepEqual(before.Groups[g.ID], g) {
		t.Fatal("closed state or pre-snapshot link lost during group update")
	}
	d = &state.Delta{AddSnapshots: []*state.Snapshot{f.snapshot("auto_restore")}, RemoveSnapshots: []string{pre.ID},
		Memo: &state.Memo{Request: f.Replay.Request, Status: 199}}
	err := write(t, repo, f.Scope, d)
	wantStep(t, err, "save replay")
	wantSQLState(t, err, "23514")
	if !reflect.DeepEqual(before, read(t, repo, f.Scope)) {
		t.Fatal("late error committed a snapshot insertion, removal or group unlink")
	}
	d.Memo = nil
	testdb.Require(t, write(t, repo, f.Scope, d))
	after := read(t, repo, f.Scope)
	g.PreSnapshotID = ""
	if len(after.Snapshots) != 1 || after.Snapshots[pre.ID] != nil || !reflect.DeepEqual(after.Groups[g.ID], g) {
		t.Fatal("retention left a stale pre-snapshot ID or changed group history")
	}
	wantSnapshot(t, after.Snapshots[d.AddSnapshots[0].ID], d.AddSnapshots[0], true)
}

func TestSnapshotCrossBookChangesRollBackTheWholeDelta(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	f.History, f.Snapshots, other.History, other.Snapshots = true, true, true, true
	foreign := other.snapshot("manual")
	group := other.group()
	testdb.Require(t, write(t, repo, other.Scope, &state.Delta{
		Groups: []*state.Group{group}, AddSnapshots: []*state.Snapshot{foreign},
	}))
	before, kept := read(t, repo, f.Scope), read(t, repo, other.Scope)
	denied := f.Scope
	denied.UserID = other.UserID
	for _, writing := range []bool{true, false} {
		denied.Write = writing
		err := repo.Run(t.Context(), denied, func(*state.Image) (*state.Delta, error) {
			t.Fatal("nonmember received a snapshot")
			return nil, nil
		})
		wantMissing(t, err)
	}
	s := f.snapshot("auto_ai")
	s.GroupID = group.ID
	member := f.snapshot("manual")
	member.MemberID = other.member
	badRecord := f.snapshot("manual", other.record("item", "", core.Data{"title": "雾川"}))
	mismatch := f.snapshot("manual")
	mismatch.Records[core.Key{Kind: "page", ID: core.NewID()}] = f.record("page", "", core.Data{"title": "星原"})
	for _, tc := range []struct {
		snapshot   *state.Snapshot
		step, code string
	}{
		{foreign, "validate snapshot", ""},
		{badRecord, "validate snapshot", ""},
		{mismatch, "validate snapshot", ""},
		{s, "add snapshot", "23503"},
		{member, "commit book transaction", "23503"},
	} {
		d := &state.Delta{Records: []core.Record{f.record("item", "", core.Data{"title": "星原"})},
			Groups: []*state.Group{f.group()}, AddSnapshots: []*state.Snapshot{f.snapshot("manual"), tc.snapshot}}
		err := write(t, repo, f.Scope, d)
		wantStep(t, err, tc.step)
		if tc.code != "" {
			wantSQLState(t, err, tc.code)
		}
	}
	wantStep(t, write(t, repo, f.Scope, &state.Delta{RemoveSnapshots: []string{foreign.ID}}), "remove snapshot")
	badGroup := f.group()
	badGroup.PreSnapshotID = foreign.ID
	wantStep(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{badGroup}}), "check pre-snapshot")
	if !reflect.DeepEqual(read(t, repo, f.Scope), before) || !reflect.DeepEqual(read(t, repo, other.Scope), kept) {
		t.Fatal("rejected delta changed snapshot, entity or group state")
	}
}

func (f fixture) aiGroup(summary string) *state.Group {
	g := f.group()
	g.Via, g.ConnectionID, g.ClientName, g.Summary = core.MCP, core.NewID(), "团团", &summary
	return g
}

func TestBaselineSourcesUseLatestEntityVersionAndRedactMixedGroups(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	first, second := f.aiGroup("雾川"), f.aiGroup("星原")
	second.CreatedAt = first.CreatedAt.Add(time.Second)
	first.UpdatedAt, second.UpdatedAt = second.CreatedAt.Add(time.Second), second.CreatedAt
	a := f.record("item", "", core.Data{"title": "雾川"})
	b, c := core.Clone(a), core.Clone(a)
	b.Version, b.Data["title"], b.UpdatedAt = 2, "星原", second.CreatedAt
	c.Version, c.UpdatedAt = 3, first.UpdatedAt
	public := f.record("day", "2026-12-02", core.Data{"city": "星原"})
	private := f.expense()
	private.PrivateTo = f.UserID
	core.Object(private.Data["split"])["mode"] = "personal"
	ops := []state.Operation{
		operation(first, "create", nil, a),
		operation(second, "update", &a, b),
		operation(second, "create", nil, public),
		operation(second, "create", nil, private),
		operation(first, "update", &b, c),
	}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{a, b, public, private, c},
		Groups: []*state.Group{first, second}, Ops: ops}))
	if img := read(t, repo, f.Scope); len(img.Sources) > 0 {
		t.Fatal("loaded attribution without a final")
	}
	foreign := other.group()
	operation(foreign, "create", nil, other.record("item", "", core.Data{"title": "星原"}))
	testdb.Require(t, write(t, repo, other.Scope, &state.Delta{Groups: []*state.Group{foreign}, Ops: foreign.Ops}))
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{AddSnapshots: []*state.Snapshot{f.snapshot("final", a)}}))
	img := read(t, repo, f.Scope)
	if len(img.Groups) != 0 || len(img.Sources) != 3 {
		t.Fatal("ordinary baseline read loaded full history or attributed another book")
	}
	first.Ops, second.Ops, second.Summary = nil, nil, nil
	if !reflect.DeepEqual(img.Sources[a.Key], first) {
		t.Fatal("latest version lost the earlier group's public attribution")
	}
	if !reflect.DeepEqual(img.Sources[public.Key], second) || !reflect.DeepEqual(img.Sources[private.Key], second) {
		t.Fatal("mixed group leaked summary or returned an operation body")
	}
	peer := f.Scope
	peer.UserID = core.NewID()
	member := f.record("member", "", core.Data{"name": "小禾", "status": "active", "order": 2, "color": 1, "_user_id": peer.UserID})
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{member}}))
	otherSources := read(t, repo, peer).Sources
	if len(otherSources) != 2 || otherSources[private.Key] != nil || !reflect.DeepEqual(otherSources[public.Key], second) {
		t.Fatal("mixed group must keep public attribution only for the peer")
	}
	f.History = true
	img = read(t, repo, f.Scope)
	if len(img.Sources) != 0 || len(img.Groups) != 2 || img.Groups[second.ID].Summary == nil {
		t.Fatal("history did not preserve the original summary for authorized projections")
	}
}

func TestBaselineSourceRedactsSummaryWhenOnlyBeforeImageWasPrivate(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	first, second := f.aiGroup("雾川"), f.aiGroup("星原")
	private := f.expense()
	private.PrivateTo = f.UserID
	core.Object(private.Data["split"])["mode"] = "personal"
	shared := core.Clone(private)
	shared.Version, shared.PrivateTo = 2, ""
	core.Object(shared.Data["split"])["mode"] = "equal"
	day := f.record("day", "2026-12-02", core.Data{"city": "星原"})
	ops := []state.Operation{
		operation(first, "create", nil, private),
		operation(second, "update", &private, shared),
		operation(second, "create", nil, day),
	}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{private, shared, day}, Groups: []*state.Group{first, second}, Ops: ops,
		AddSnapshots: []*state.Snapshot{f.snapshot("final", private)},
	}))
	src := read(t, repo, f.Scope).Sources[day.Key]
	if src == nil || src.ID != second.ID || src.Summary != nil {
		t.Fatal("summary exposed an operation's private before image")
	}
}

func TestSnapshotRejectsDuplicatesUpdatesAndForeignRecordSQL(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f, other := newBook(t, repo), newBook(t, repo)
	f.Snapshots = true
	s := f.snapshot("manual", f.record("item", "", core.Data{"title": "雾川"}))
	d := &state.Delta{AddSnapshots: []*state.Snapshot{s}}
	testdb.Require(t, write(t, repo, f.Scope, d))
	before := read(t, repo, f.Scope)
	d.AddSnapshots[0].Kind = "final"
	err := write(t, repo, f.Scope, d)
	wantStep(t, err, "add snapshot")
	wantSQLState(t, err, "23505")
	_, err = pool.Exec(t.Context(), "UPDATE tp_snapshots SET name = NULL WHERE id = $1", s.ID)
	wantConstraint(t, err, "23514", "tp_snapshots_immutable")
	_, err = pool.Exec(t.Context(), insertSnapshotSQL, core.NewID(), f.BookID, "manual", s.Name, f.member,
		"", f.Now, f.Now, []core.Record{other.record("item", "", core.Data{"title": "星原"})})
	wantConstraint(t, err, "23514", "tp_snapshots_records")
	if !reflect.DeepEqual(read(t, repo, f.Scope), before) {
		t.Fatal("invalid insert or update changed immutable content")
	}
}
