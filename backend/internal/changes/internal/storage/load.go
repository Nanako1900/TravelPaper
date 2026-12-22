package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func load(ctx context.Context, tx pgx.Tx, s state.Scope) (*state.Image, error) {
	if s.UserID != "" {
		if err := checkMember(ctx, tx, s); err != nil {
			return nil, err
		}
	}
	img := state.NewImage()
	if !s.Write && s.ReadPlan != (state.ReadPlan{}) {
		return img, loadProjection(ctx, tx, s, img)
	}
	if err := loadRows(ctx, tx, s.BookID, img, recordsSQL, readRecord); err != nil {
		return nil, diagnostic.At("storage", "load entities", err)
	}
	if err := loadSnapshots(ctx, tx, s, img); err != nil {
		return nil, err
	}
	if s.History {
		if err := loadRows(ctx, tx, s.BookID, img, groupsSQL, readGroup); err != nil {
			return nil, diagnostic.At("storage", "load change sets", err)
		}
		if err := loadRows(ctx, tx, s.BookID, img, operationsSQL, readOperation); err != nil {
			return nil, diagnostic.At("storage", "load operations", err)
		}
		if err := loadRows(ctx, tx, s.BookID, img, trashSQL, readTrash); err != nil {
			return nil, diagnostic.At("storage", "load trash", err)
		}
	}
	if s.Replay != nil {
		if err := loadMemo(ctx, tx, s, img); err != nil {
			return nil, diagnostic.At("storage", "load replay", err)
		}
	}
	return img, nil
}

func loadRows(ctx context.Context, tx pgx.Tx, bookID string, img *state.Image, sql string,
	read func(pgx.Row, *state.Image) error, extra ...any) error {
	rows, err := tx.Query(ctx, sql, append([]any{bookID}, extra...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows, img); err != nil {
			return err
		}
	}
	return rows.Err()
}

const recordsSQL = `SELECT book_id::text, kind, entity_key, version, data, e.created_at,
	e.updated_at, updated_by_member_id::text, coalesce(private_to::text, ''), deleted_at,
	coalesce(u.id::text,''), u.avatar_url
	FROM tp_entities e LEFT JOIN tp_users u ON u.id = CASE WHEN e.kind = 'member'
	AND pg_input_is_valid(e.data->>'_user_id', 'uuid') THEN (e.data->>'_user_id')::uuid END
	WHERE book_id = $1`

func readRecord(row pgx.Row, img *state.Image) error {
	var r core.Record
	var data []byte
	var user string
	var avatar *string
	if err := row.Scan(&r.BookID, &r.Kind, &r.ID, &r.Version, &data, &r.CreatedAt,
		&r.UpdatedAt, &r.By, &r.PrivateTo, &r.DeletedAt, &user, &avatar); err != nil {
		return err
	}
	if user != "" {
		img.Avatars[user] = avatar
	}
	if err := core.Decode(data, &r.Data); err != nil {
		return err
	}
	r.CreatedAt, r.UpdatedAt = r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	if r.DeletedAt != nil {
		*r.DeletedAt = r.DeletedAt.UTC()
	}
	img.Records[r.Key] = r
	return nil
}

const groupColumns = `g.id::text, g.book_id::text, g.user_id::text, g.member_id::text, g.via,
	coalesce(g.ai_connection_id::text, ''), coalesce(g.client_name, ''), g.status,
	g.created_at, g.updated_at, g.closed, coalesce(s.id::text, ''), coalesce(s.kind='auto_restore', false)`

const groupTables = ` FROM tp_change_sets g LEFT JOIN tp_snapshots s
	ON s.book_id = g.book_id AND s.change_set_id = g.id`

const groupsSQL = `SELECT ` + groupColumns + `, g.summary, g.pending` + groupTables + ` WHERE g.book_id = $1`

func scanGroup(row pgx.Row, g *state.Group, extra ...any) error {
	fields := []any{&g.ID, &g.BookID, &g.UserID, &g.MemberID, &g.Via,
		&g.ConnectionID, &g.ClientName, &g.Status, &g.CreatedAt, &g.UpdatedAt,
		&g.Closed, &g.PreSnapshotID, &g.Restored, &g.Summary}
	if err := row.Scan(append(fields, extra...)...); err != nil {
		return err
	}
	g.CreatedAt, g.UpdatedAt = g.CreatedAt.UTC(), g.UpdatedAt.UTC()
	return nil
}

func readGroup(row pgx.Row, img *state.Image) error {
	var g state.Group
	var pending []byte
	if err := scanGroup(row, &g, &pending); err != nil {
		return err
	}
	if pending != nil {
		if err := core.Decode(pending, &g.Pending); err != nil {
			return err
		}
	}
	img.Groups[g.ID] = &g
	return nil
}

const operationsSQL = `SELECT o.id::text, o.change_set_id::text, o.seq, o.action,
	o.before_data, o.after_data, o.fields, coalesce(r.inverse_op_id::text, '')
	FROM tp_operations o JOIN tp_change_sets g ON g.id = o.change_set_id
	LEFT JOIN tp_reversals r ON r.original_op_id = o.id
	WHERE g.book_id = $1 ORDER BY o.change_set_id, o.seq`

func readOperation(row pgx.Row, img *state.Image) error {
	var op state.Operation
	var before, after, fields []byte
	var inverse string
	if err := row.Scan(&op.ID, &op.GroupID, &op.Seq, &op.Action, &before, &after, &fields, &inverse); err != nil {
		return err
	}
	if before != nil {
		if err := core.Decode(before, &op.Before); err != nil {
			return err
		}
	}
	if err := core.Decode(after, &op.After); err != nil {
		return err
	}
	if err := core.Decode(fields, &op.Fields); err != nil {
		return err
	}
	g := img.Groups[op.GroupID]
	g.Ops = append(g.Ops, op)
	if inverse != "" {
		img.Reversed[op.ID] = inverse
	} else if op.Action == "delete" && op.After.Kind == "snapshot" {
		if s := img.Snapshots[op.After.ID]; s != nil {
			s.Hidden = true
		}
	}
	return nil
}

const trashSQL = `SELECT id::text, book_id::text, kind, entity_key, deleted_version,
	deleted_by_member_id::text, deleted_at, expires_at FROM tp_trash WHERE book_id = $1`

func readTrash(row pgx.Row, img *state.Image) error {
	var t state.Trash
	if err := row.Scan(&t.ID, &t.BookID, &t.Key.Kind, &t.Key.ID, &t.Version,
		&t.MemberID, &t.DeletedAt, &t.ExpiresAt); err != nil {
		return err
	}
	t.DeletedAt, t.ExpiresAt = t.DeletedAt.UTC(), t.ExpiresAt.UTC()
	img.Trash[t.ID] = t
	return nil
}

func loadMemo(ctx context.Context, tx pgx.Tx, s state.Scope, img *state.Image) error {
	var m state.Memo
	var digest []byte
	err := tx.QueryRow(ctx, `SELECT request_hash, response_status, response_body, coalesce(change_set_id::text, ''),
		coalesce(k.member_id::text,g.member_id::text,'') FROM tp_idempotency_keys k
		LEFT JOIN tp_change_sets g ON g.id=k.change_set_id
		WHERE actor_scope = $1 AND key_hash = $2 AND expires_at > $3`,
		s.Replay.Actor[:], s.Replay.Key[:], s.Now).Scan(&digest, &m.Status, &m.Body, &m.GroupID, &m.MemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	copy(m.Request[:], digest)
	img.Replay = &m
	return nil
}
