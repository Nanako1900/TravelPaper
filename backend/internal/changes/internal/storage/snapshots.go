package storage

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const snapshotColumns = `SELECT id::text, book_id::text, kind, name,
	coalesce(created_by_member_id, ''), coalesce(change_set_id::text, ''),
	to_char(local_day, 'YYYY-MM-DD'), created_at, seq, `

// Two saves can share a timestamp. The book lock orders inserts, so the
// identity column gives a stable latest final even if the clock moves back.
const latestFinal = ` FROM tp_snapshots WHERE book_id = $1 AND kind = 'final'
	AND NOT EXISTS (SELECT FROM tp_operations o
		JOIN tp_change_sets g ON g.id=o.change_set_id AND g.book_id=tp_snapshots.book_id
		LEFT JOIN tp_reversals r ON r.original_op_id=o.id
		WHERE o.kind='snapshot' AND o.entity_key=tp_snapshots.id::text
		AND o.action='delete' AND r.original_op_id IS NULL)
	ORDER BY seq DESC LIMIT 1`

const (
	finalSQL     = snapshotColumns + `records` + latestFinal
	snapshotsSQL = snapshotColumns + `records FROM tp_snapshots WHERE book_id = $1`
	metadataSQL  = snapshotColumns + `CASE WHEN seq = (SELECT seq` + latestFinal + `)
		THEN records END FROM tp_snapshots WHERE book_id = $1`
)

func loadSnapshots(ctx context.Context, tx pgx.Tx, s state.Scope, img *state.Image) error {
	query := finalSQL
	if s.Snapshots {
		query = snapshotsSQL
	} else if s.Write {
		query = metadataSQL
	}
	if err := loadRows(ctx, tx, s.BookID, img, query, readSnapshot); err != nil {
		return diagnostic.At("storage", "load snapshots", err)
	}
	// Only a daily save without creator attribution can have a persisted
	// audience. Ordinary reads load at most the final and skip this join.
	var daily, linked bool
	for _, snap := range img.Snapshots {
		daily = daily || snap.Kind == "auto_daily" && snap.MemberID == ""
		linked = linked || snap.GroupID != ""
	}
	if daily {
		if err := loadRows(ctx, tx, s.BookID, img, dailyOwnersSQL, readDailyOwner); err != nil {
			return diagnostic.At("storage", "load private daily saves", err)
		}
	}
	// Ordinary writers have no journal. Resolve coverage for today's
	// linked saves without transferring any operation bodies.
	if linked && s.Write && !s.History {
		if err := loadRows(ctx, tx, s.BookID, img, privateGroupsSQL, readDailyOwner, s.Now.UTC()); err != nil {
			return diagnostic.At("storage", "load daily coverage", err)
		}
	}
	if !s.History {
		for _, snapshot := range img.Snapshots {
			if snapshot.Kind == "final" {
				err := loadRows(ctx, tx, s.BookID, img, sourcesSQL, readSource, s.UserID)
				return diagnostic.At("storage", "load change sources", err)
			}
		}
	}
	return nil
}

const dailyOwnersSQL = `SELECT s.id::text, d.user_id::text FROM tp_snapshots s
	JOIN tp_daily_owners d ON d.snapshot_id=s.id WHERE s.book_id=$1 AND s.kind='auto_daily'`

// UTC-12 through UTC+14 span at most the adjacent calendar dates.
// Check both sides of each operation just like journal.Visible.
const privateGroupsSQL = `
	SELECT s.id::text,g.user_id::text
	FROM tp_snapshots s JOIN tp_change_sets g ON g.book_id=s.book_id AND g.id=s.change_set_id
	WHERE s.book_id=$1 AND s.local_day BETWEEN $2::date-1 AND $2::date+1
	AND s.kind IN ('auto_ai','auto_restore')
	AND NOT EXISTS (SELECT FROM tp_operations o WHERE o.change_set_id=g.id
		AND o.before_data->>'private_to' IS NULL AND o.after_data->>'private_to' IS NULL)
	AND NOT EXISTS (SELECT FROM jsonb_array_elements(g.pending) op
		WHERE op#>>'{Before,private_to}' IS NULL AND op#>>'{After,private_to}' IS NULL)`

func readDailyOwner(row pgx.Row, img *state.Image) error {
	var id, user string
	if err := row.Scan(&id, &user); err != nil {
		return err
	}
	if s := img.Snapshots[id]; s != nil {
		s.PrivateTo = user
	}
	return nil
}

func readSnapshot(row pgx.Row, img *state.Image) error {
	var s state.Snapshot
	var data []byte
	if err := row.Scan(&s.ID, &s.BookID, &s.Kind, &s.Name, &s.MemberID,
		&s.GroupID, &s.Day, &s.CreatedAt, &s.Seq, &data); err != nil {
		return err
	}
	s.CreatedAt = s.CreatedAt.UTC()
	if data != nil {
		var records []core.Record
		if err := core.Decode(data, &records); err != nil {
			return err
		}
		s.Records = make(map[core.Key]core.Record, len(records))
		for _, r := range records {
			if r.BookID != s.BookID {
				return errors.New("wrong snapshot book")
			}
			if _, exists := s.Records[r.Key]; exists {
				return errors.New("duplicate snapshot record")
			}
			s.Records[r.Key] = r
		}
	}
	img.Snapshots[s.ID] = &s
	return nil
}

// An older group may append a newer version after another group edits the
// same record. Order by entity version, never by the group's creation time.
// Only project attribution. Even a public operation must not expose a
// summary from a group that also changed private content.
// Apply visibility *after* choosing the newest revision. Otherwise a
// private write may be attributed to an older public operation. Origin
// checks current ownership, just as the full journal checks all three.
const sourcesSQL = `WITH latest AS (
	SELECT DISTINCT ON (o.kind, o.entity_key) o.kind, o.entity_key, o.change_set_id,
		o.before_data->>'private_to' AS old_owner, o.after_data->>'private_to' AS new_owner
	FROM tp_operations o JOIN tp_change_sets g ON g.id = o.change_set_id
	WHERE g.book_id = $1 AND g.status NOT IN ('held', 'discarded')
	ORDER BY o.kind, o.entity_key, o.after_version DESC, o.id DESC
) SELECT ` + groupColumns + `,
	CASE WHEN NOT EXISTS (SELECT 1 FROM tp_operations p WHERE p.change_set_id = g.id
		AND (p.before_data ? 'private_to' OR p.after_data ? 'private_to')) THEN g.summary END,
	latest.kind, latest.entity_key` + groupTables + `
	JOIN latest ON latest.change_set_id = g.id WHERE g.book_id = $1
	AND coalesce(latest.old_owner, '') IN ('', $2::text)
	AND coalesce(latest.new_owner, '') IN ('', $2::text)`

func readSource(row pgx.Row, img *state.Image) error {
	var key core.Key
	var g state.Group
	if err := scanGroup(row, &g, &key.Kind, &key.ID); err != nil {
		return err
	}
	img.Sources[key] = &g
	return nil
}

const insertSnapshotSQL = `INSERT INTO tp_snapshots
	(id, book_id, kind, name, created_by_member_id, change_set_id, local_day, created_at, records)
	VALUES ($1, $2, $3, $4, nullif($5, ''), nullif($6, '')::uuid, $7, $8, $9)`

func (w *writes) snapshots(bookID string, d *state.Delta) error {
	for _, s := range d.AddSnapshots {
		if s == nil || s.BookID != bookID || s.Records == nil {
			return errors.New("invalid snapshot")
		}
		day, err := time.Parse(time.DateOnly, s.Day)
		if err != nil {
			return err
		}
		records := make([]core.Record, 0, len(s.Records))
		for key, r := range s.Records {
			if key != r.Key || r.BookID != bookID {
				return errors.New("invalid snapshot record")
			}
			records = append(records, r)
		}
		slices.SortFunc(records, func(a, b core.Record) int {
			return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
		})
		w.add("add snapshot", insertSnapshotSQL, s.ID, s.BookID, s.Kind, s.Name, s.MemberID,
			s.GroupID, day, s.CreatedAt, records)
		if s.PrivateTo != "" {
			if s.Kind != "auto_daily" || s.MemberID != "" || !core.ValidID(s.PrivateTo) {
				return errors.New("invalid daily audience")
			}
			w.add("save private daily audience", "INSERT INTO tp_daily_owners (snapshot_id, user_id) VALUES ($1, $2)", s.ID, s.PrivateTo)
		}
	}
	// The snapshot owns the link. A group carrying a link must agree with
	// the persisted one, including when the pair is created in this delta.
	for _, g := range d.Groups {
		if g.PreSnapshotID != "" {
			w.add("check pre-snapshot", `SELECT 1 FROM tp_snapshots
				WHERE book_id = $1 AND id = $2 AND change_set_id = $3`, bookID, g.PreSnapshotID, g.ID)
		}
	}
	for _, id := range d.RemoveSnapshots {
		w.add("remove snapshot", `DELETE FROM tp_snapshots WHERE book_id = $1 AND id = $2`, bookID, id)
	}
	return nil
}
