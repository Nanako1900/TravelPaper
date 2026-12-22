package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/journal"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Project both owners and the current binding, including tombstones. Pending
// edits use the same visibility rules as committed operations. Never send
// fields, old versions of the book, or the pending command list to the caller.
const headsSQL = `WITH ops AS (
	SELECT o.change_set_id AS gid, o.id::text AS id, o.seq, o.action, o.before_data AS b, o.after_data AS a,
		coalesce(r.inverse_op_id::text,'') AS inverse
	FROM tp_operations o JOIN tp_change_sets g ON g.id=o.change_set_id
	LEFT JOIN tp_reversals r ON r.original_op_id=o.id
	WHERE g.book_id=$1 AND g.id=ANY($2::uuid[]) AND g.status NOT IN ('held','discarded')
	UNION ALL
	SELECT g.id, p->>'ID', ord::int, p->>'Action', NULLIF(p->'Before','null'::jsonb), p->'After',''
	FROM tp_change_sets g CROSS JOIN LATERAL jsonb_array_elements(g.pending) WITH ORDINALITY AS proposed(p,ord)
	WHERE g.book_id=$1 AND g.id=ANY($2::uuid[]) AND g.status IN ('held','discarded')
)
SELECT gid::text,id,seq,action,inverse,b IS NOT NULL,coalesce(b->>'kind',''),coalesce(b->>'book_id',''),coalesce(b->>'private_to',''),
	a->>'kind',a->>'key',a->>'book_id',coalesce(a->>'private_to',''),coalesce(e.private_to::text,'')
FROM ops LEFT JOIN tp_entities e ON e.book_id=$1 AND e.kind=a->>'kind' AND e.entity_key=a->>'key'
	AND e.private_to IS NOT NULL`

func loadHeads(ctx context.Context, tx pgx.Tx, s state.Scope, img *state.Image, ids []string) error {
	err := loadRows(ctx, tx, s.BookID, img, headsSQL, readHead, ids)
	return diagnostic.At("storage", "load operation headers", err)
}

func readHead(row pgx.Row, img *state.Image) error {
	var op state.Operation
	var before core.Record
	var present bool
	var inverse, owner string
	r := &op.After
	if err := row.Scan(&op.GroupID, &op.ID, &op.Seq, &op.Action, &inverse,
		&present, &before.Kind, &before.BookID, &before.PrivateTo, &r.Kind, &r.ID, &r.BookID, &r.PrivateTo, &owner); err != nil {
		return err
	}
	if present {
		op.Before = &before
	}
	g := img.Groups[op.GroupID]
	if owner != "" {
		if _, loaded := img.Records[r.Key]; !loaded {
			img.Records[r.Key] = core.Record{Key: r.Key, BookID: g.BookID, PrivateTo: owner}
		}
	}
	if inverse != "" {
		img.Reversed[op.ID] = inverse
	}
	if g.Status == "held" || g.Status == "discarded" {
		g.Pending = append(g.Pending, op)
	} else {
		g.Ops = append(g.Ops, op)
	}
	return nil
}

// The first window includes the cursor itself so an inaccessible, missing
// or filtered cursor cannot be used as an oracle. Later windows advance
// strictly past the last inspected group. Only all-visible status filters
// (held/discarded) can safely narrow down the candidates before projection.
const groupsWindowSQL = `SELECT ` + groupColumns + `,g.summary,NULL::jsonb` + groupTables + `
	WHERE g.book_id=$1 AND ($2::uuid IS NULL OR
		((g.created_at,g.id)<(SELECT created_at,id FROM tp_change_sets WHERE book_id=$1 AND id=$2)
		OR ($3::boolean AND g.id=$2)))
	AND ($4::text='' OR g.status=$4 OR ($4 NOT IN ('held','discarded') AND g.status NOT IN ('held','discarded')))
	ORDER BY g.created_at DESC,g.id DESC LIMIT $5`

func loadActivity(ctx context.Context, tx pgx.Tx, s state.Scope, img *state.Image) error {
	page := *s.ReadPlan.Activity
	if page.Limit == 0 {
		page.Limit = 20
	}
	if !journal.ValidStatus(page.Status) || page.Limit < 1 || page.Limit > 100 || page.Cursor != "" && !core.ValidID(page.Cursor) {
		return &core.Error{Code: core.NotFound}
	}
	j := journal.View{Image: img, BookID: s.BookID, Actor: core.Actor{UserID: s.UserID}, Status: page.Status}
	var anchor any
	if page.Cursor != "" {
		anchor = page.Cursor
	}
	var preview []*state.Operation
	found := 0
	batch := page.Limit + 2
	for first := true; found <= page.Limit; first = false {
		var ids []string
		err := loadRows(ctx, tx, s.BookID, img, groupsWindowSQL, func(row pgx.Row, img *state.Image) error {
			var g state.Group
			var pending []byte
			if err := scanGroup(row, &g, &pending); err != nil {
				return err
			}
			img.Groups[g.ID] = &g
			ids = append(ids, g.ID)
			return nil
		}, anchor, first, page.Status, batch)
		if err != nil {
			return diagnostic.At("storage", "load activity window", err)
		}
		if len(ids) == 0 {
			break
		}
		if err := loadHeads(ctx, tx, s, img, ids); err != nil {
			return err
		}
		if first && page.Cursor != "" && (ids[0] != page.Cursor || !j.Matches(img.Groups[page.Cursor])) {
			return &core.Error{Code: core.NotFound}
		}
		for _, id := range ids {
			g := img.Groups[id]
			if !j.Matches(g) {
				delete(img.Groups, id)
				continue
			}
			if id == page.Cursor {
				continue
			}
			found++
			if found <= page.Limit {
				ops := j.VisibleOperations(g)
				preview = append(preview, ops[:min(len(ops), journal.PreviewLimit)]...)
			}
		}
		if len(ids) < batch {
			break
		}
		anchor = ids[len(ids)-1]
		batch = min(batch*2, 100)
	}
	return loadPreview(ctx, tx, s.BookID, preview)
}

// Fetch at most 20 visible operations per selected group, including held
// proposals. Use the exact slots inspected above under the same snapshot.
const previewsSQL = `WITH slots AS (
	SELECT x.*, g.pending FROM unnest($2::uuid[], $3::integer[]) WITH ORDINALITY AS x(gid,seq,ord)
	JOIN tp_change_sets g ON g.id=x.gid AND g.book_id=$1
), edits AS (
	SELECT s.ord,o.before_data AS b,o.after_data AS a,o.fields AS fields FROM slots s
	JOIN tp_operations o ON o.change_set_id=s.gid AND o.seq=s.seq WHERE s.pending IS NULL
	UNION ALL
	SELECT s.ord,p->'Before',p->'After',p->'Fields'
	FROM slots s CROSS JOIN LATERAL (SELECT s.pending->(s.seq-1) AS p) proposed WHERE s.pending IS NOT NULL
)
SELECT ord, jsonb_build_object('title',b#>'{data,title}','name',b#>'{data,name}',
	'description',b#>'{data,description}','filename',b#>'{data,filename}','enabled',b#>'{data,enabled}'),
	jsonb_build_object('title',a#>'{data,title}','name',a#>'{data,name}',
	'description',a#>'{data,description}','filename',a#>'{data,filename}','enabled',a#>'{data,enabled}'),
	fields FROM edits`

func loadPreview(ctx context.Context, tx pgx.Tx, book string, ops []*state.Operation) error {
	if len(ops) == 0 {
		return nil
	}
	ids := make([]string, len(ops))
	slots := make([]int, len(ops))
	for i, op := range ops {
		ids[i], slots[i] = op.GroupID, op.Seq
	}
	rows, err := tx.Query(ctx, previewsSQL, book, ids, slots)
	if err != nil {
		return diagnostic.At("storage", "load activity previews", err)
	}
	defer rows.Close()
	loaded := 0
	for rows.Next() {
		if err = readPreview(rows, ops); err != nil {
			return diagnostic.At("storage", "decode activity preview", err)
		}
		loaded++
	}
	if err = rows.Err(); err == nil && loaded != len(ops) {
		err = errors.New("incomplete operation preview")
	}
	return diagnostic.At("storage", "read activity previews", err)
}

func readPreview(row pgx.Row, ops []*state.Operation) error {
	var n int
	var before, after, fields []byte
	if err := row.Scan(&n, &before, &after, &fields); err != nil {
		return err
	}
	op := ops[n-1]
	if before != nil && op.Before != nil {
		if err := core.Decode(before, &op.Before.Data); err != nil {
			return err
		}
	}
	if after != nil {
		if err := core.Decode(after, &op.After.Data); err != nil {
			return err
		}
	}
	if fields != nil {
		return core.Decode(fields, &op.Fields)
	}
	return nil
}
