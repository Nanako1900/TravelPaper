package changes

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Snapshot is a read-only book image. The same actor and visibility checks
// apply to both sides of a comparison, including a comparison with "now".
type Snapshot struct {
	ID, Kind, MemberID, GroupID string
	Name                        *string
	CreatedAt                   time.Time
	CurrentFinal                bool
	View                        *View
}

// HasBook excludes the empty before-image saved when an AI opens a book.
// That version can be compared and exported but cannot be published.
func (s Snapshot) HasBook() bool {
	_, ok := s.View.Get("book", s.View.BookID)
	return ok
}

// ReadSnapshots loads history and snapshots under a single read transaction.
func (e *Engine) ReadSnapshots(ctx context.Context, a core.Actor, id string, fn func(*View) error) error {
	return e.read(ctx, a, id, Policy{History: true, Snapshots: true}, fn)
}

func (v *View) currentFinal() *state.Snapshot { return v.latestFinal(false) }

// Attention only needs the current final's name, creator and date.
func (v *View) latestFinal(metadata bool) *state.Snapshot {
	var best *state.Snapshot
	for _, s := range v.image.Snapshots {
		if !s.Hidden && (metadata || s.Records != nil) && s.BookID == v.BookID && s.Kind == "final" && (best == nil || s.Seq > best.Seq) {
			best = s
		}
	}
	return best
}

// Final selects the current agreed version. It is loaded on ordinary reads.
func (v *View) Final() (Snapshot, bool) {
	s := v.currentFinal()
	if s == nil {
		return Snapshot{}, false
	}
	return v.snapshot(s, s), true
}

func (v *View) snapshot(s, current *state.Snapshot) Snapshot {
	img := state.NewImage()
	img.AsOf = s.CreatedAt
	img.Records = s.Records
	img.Avatars = v.image.Avatars
	old := &View{BookID: v.BookID, Actor: v.Actor, Now: s.CreatedAt, image: img, engine: v.engine}
	member := s.MemberID
	if s.Kind == "auto_daily" || s.Kind == "auto_import" {
		member = ""
	}
	return Snapshot{ID: s.ID, Kind: s.Kind, MemberID: member, GroupID: s.GroupID, Name: core.Clone(s.Name), CreatedAt: s.CreatedAt, CurrentFinal: current == s, View: old}
}

func (v *View) visibleSnapshot(s *state.Snapshot, legacy map[dailyTrigger]bool) bool {
	if s == nil || s.Hidden || s.BookID != v.BookID || s.Records == nil {
		return false
	}
	if s.Kind == "auto_daily" {
		if s.PrivateTo != "" {
			return s.PrivateTo == v.Actor.UserID
		}
		if s.MemberID != "" && !legacy[trigger(s.MemberID, s.CreatedAt)] {
			return false
		}
	}
	return s.GroupID == "" || v.journal().StatusOf(v.image.Groups[s.GroupID]) != ""
}

type dailyTrigger struct {
	member string
	at     int64
}

func trigger(member string, at time.Time) dailyTrigger {
	return dailyTrigger{member, at.UnixMicro()}
}

// Pre-upgrade rows recorded the first member but no audience. Index only
// matching trigger instants, once per listing. Never let a later public
// operation in the same group disclose an earlier private save. If the
// corresponding journal entry is missing, fail closed.
func (v *View) legacyDailyVisibility() map[dailyTrigger]bool {
	var visible map[dailyTrigger]bool
	for _, s := range v.image.Snapshots {
		if s.BookID == v.BookID && s.Kind == "auto_daily" && s.MemberID != "" {
			if visible == nil {
				visible = make(map[dailyTrigger]bool)
			}
			visible[trigger(s.MemberID, s.CreatedAt)] = false
		}
	}
	if visible == nil {
		return nil
	}
	j := v.journal()
	for _, group := range v.image.Groups {
		if group.BookID != v.BookID {
			continue
		}
		for _, op := range group.Ops {
			key := trigger(group.MemberID, op.After.UpdatedAt)
			if _, ok := visible[key]; ok && j.Visible(op) {
				visible[key] = true
			}
		}
	}
	return visible
}

// Snapshots returns newest first, omitting private-only groups before paging.
func (v *View) Snapshots() []Snapshot {
	current := v.currentFinal()
	legacy := v.legacyDailyVisibility()
	rows := make([]*state.Snapshot, 0, len(v.image.Snapshots))
	for _, s := range v.image.Snapshots {
		if v.visibleSnapshot(s, legacy) {
			rows = append(rows, s)
		}
	}
	slices.SortFunc(rows, func(a, b *state.Snapshot) int { return cmp.Compare(b.Seq, a.Seq) })
	out := make([]Snapshot, len(rows))
	for i, s := range rows {
		out[i] = v.snapshot(s, current)
	}
	return out
}

// Snapshot returns one visible version within ReadSnapshots.
func (v *View) Snapshot(id string) (Snapshot, error) {
	s := v.image.Snapshots[id]
	var legacy map[dailyTrigger]bool
	if s != nil && s.Kind == "auto_daily" && s.MemberID != "" {
		legacy = v.legacyDailyVisibility()
	}
	if !v.visibleSnapshot(s, legacy) {
		return Snapshot{}, &core.Error{Code: core.NotFound}
	}
	return v.snapshot(s, v.currentFinal()), nil
}

func (ed *Editor) localDay() string {
	zone := ed.Book().Data.String("timezone")
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		loc = time.UTC
	}
	return ed.Now.In(loc).Format(time.DateOnly)
}

func (ed *Editor) dailySnapshot() {
	day, private := ed.localDay(), ed.privateWrite()
	j := ed.journal()
	if !private {
		j.Actor.UserID = "" // a shared save must cover other members too
	}
	for _, s := range ed.image.Snapshots {
		if s.BookID != ed.BookID || s.Day != day || !strings.HasPrefix(s.Kind, "auto_") {
			continue
		}
		if s.Kind == "auto_daily" && s.MemberID != "" {
			// A legacy save may have been private. On the upgrade day
			// prefer one extra before-image over missing a shared one.
			continue
		}
		if g := ed.image.Groups[s.GroupID]; g != nil && j.StatusOf(g) == "" {
			continue
		}
		if s.PrivateTo == "" || private && s.PrivateTo == ed.Actor.UserID {
			return
		}
	}
	ed.autoSnapshot("auto_daily")
}

// Visibility follows both sides of the write, just like the journal.
func (ed *Editor) privateWrite() bool {
	return len(ed.delta.Ops) != 0 && !slices.ContainsFunc(ed.delta.Ops, func(op state.Operation) bool {
		return op.After.PrivateTo == "" && (op.Before == nil || op.Before.PrivateTo == "")
	})
}

func (ed *Editor) autoSnapshot(kind string) {
	s := ed.saveImage(core.NewID(), kind, nil, ed.previous.Records)
	if kind == "auto_daily" {
		s.MemberID = ""
		if ed.privateWrite() {
			s.PrivateTo = ed.Actor.UserID
		}
	}
	if kind == "auto_ai" || kind == "auto_restore" {
		s.GroupID = ed.group.ID
		ed.group.PreSnapshotID = s.ID
		ed.group.Restored = kind == "auto_restore"
	}
}

func (ed *Editor) saveImage(id, kind string, name *string, records map[core.Key]core.Record) *state.Snapshot {
	var seq int64
	for _, s := range ed.image.Snapshots {
		seq = max(seq, s.Seq)
	}
	s := &state.Snapshot{ID: id, Kind: kind, Name: name, MemberID: ed.Actor.MemberID, Seq: seq + 1,
		BookID: ed.BookID, Day: ed.localDay(), CreatedAt: ed.Now, Records: maps.Clone(records)}
	// Do not copy admission credentials or link tokens into book history.
	for k, r := range s.Records {
		if r.BookID != ed.BookID || k.Kind == "invite" || k.Kind == "share" {
			delete(s.Records, k)
		}
	}
	ed.image.Snapshots[id] = s
	ed.delta.AddSnapshots = append(ed.delta.AddSnapshots, s)
	return s
}

// SaveSnapshot stores the current book once, either as a manual save or
// directly as the new final. Copying a visible source always makes a final.
// The operation represents the immutable marker, never the book contents.
func (ed *Editor) SaveSnapshot(name, source string, final bool) (Snapshot, error) {
	records := ed.image.Records
	kind := "manual"
	if final || source != "" {
		if ed.Actor.Via != core.Web {
			return Snapshot{}, &core.Error{Code: core.HumanOnly}
		}
		kind = "final"
	}
	if source != "" {
		selected, err := ed.Snapshot(source)
		if err != nil {
			return Snapshot{}, err
		}
		if !selected.HasBook() {
			return Snapshot{}, core.Invalid("snapshot_id")
		}
		s := ed.image.Snapshots[source]
		if name == "" && s.Name != nil {
			name = *s.Name
		}
		records = s.Records
	}
	if !fields.Text(name, 80) {
		return Snapshot{}, core.Invalid("name")
	}
	if len(ed.group.Ops) >= maxOperations {
		return Snapshot{}, core.Rule("change_set_not_appendable")
	}
	s := ed.saveImage(core.NewID(), kind, &name, records)
	ed.noteSnapshot(s, core.NewID())
	return ed.snapshot(s, ed.currentFinal()), nil
}

func (ed *Editor) noteSnapshot(s *state.Snapshot, opID string) {
	r := core.Record{Key: core.Key{Kind: "snapshot", ID: s.ID}, BookID: ed.BookID, Data: core.Data{"name": *s.Name, "kind": s.Kind}, Version: 1, CreatedAt: ed.Now, UpdatedAt: ed.Now, By: ed.Actor.MemberID}
	op := state.Operation{ID: opID, GroupID: ed.group.ID, Seq: len(ed.group.Ops) + 1, Action: "create", After: r, Fields: diff(nil, r)}
	ed.group.Ops = append(ed.group.Ops, op)
	ed.delta.Ops = append(ed.delta.Ops, op)
}
