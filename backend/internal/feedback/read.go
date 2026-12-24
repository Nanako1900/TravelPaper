package feedback

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/jackc/pgx/v5"
)

func (f entry) view(owner bool) core.Data {
	d := f.payload.Pick(payloadFields...)
	d["id"], d["version"], d["status"] = f.id, f.version, f.status
	d["created_at"], d["updated_at"] = f.created.UTC(), f.updated.UTC()
	d["has_screenshot"], d["unread"], d["linked"] = f.screenshot, f.unread != nil, f.parent != nil
	d["fixed_in_build"], d["fixed_in_commit"], d["reopened"] = f.build, f.commit, f.reopened
	if owner {
		d["display_name"], d["decision"], d["draft"] = f.name, f.decision, f.draft
		d["duplicate_of"], d["task_id"] = f.parent, f.task
	}
	return d
}

func (tx transaction) detail(ctx context.Context, f entry, scope Scope) (core.Data, error) {
	if scope.Processor {
		return f.state(), nil
	}
	rows, err := tx.Query(ctx, `SELECT occurred_at,actor,kind,old_status,new_status,phrase,body
 FROM tp_feedback_events LEFT JOIN tp_feedback_replies USING(feedback_id,seq)
 WHERE feedback_id=$1 AND (visible OR $2) ORDER BY seq`, f.id, scope.Owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []core.Data{}
	for rows.Next() {
		var at time.Time
		var actor, kind, to string
		var from, phrase, body *string
		if err = rows.Scan(&at, &actor, &kind, &from, &to, &phrase, &body); err != nil {
			return nil, err
		}
		events = append(events, core.Data{"at": at.UTC(), "actor": actor, "kind": kind, "from": from, "to": to, "phrase": phrase, "text": body})
	}
	d := f.view(scope.Owner)
	d["events"] = events
	return d, rows.Err()
}

// Detail applies the same projection as version conflicts.
func (s Service) Detail(ctx context.Context, scope Scope, id string) (core.Data, error) {
	var out core.Data
	err := s.run(ctx, false, func(tx transaction) error {
		f, err := tx.get(ctx, id, scope)
		if err != nil {
			return err
		}
		out, err = tx.detail(ctx, f, scope)
		return err
	})
	return out, err
}

func pageKey(cursor string) (*time.Time, *string, error) {
	if cursor == "" {
		return nil, nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	micros, id, ok := strings.Cut(string(raw), ":")
	n, numErr := strconv.ParseInt(micros, 10, 64)
	t := time.UnixMicro(n)
	if err != nil || !ok || !core.ValidID(id) || numErr != nil || t.Year() < 1 || t.Year() > 9999 {
		return nil, nil, core.Invalid("cursor")
	}
	return &t, &id, nil
}

// List uses keyset pagination. A deletion does not invalidate the next page.
func (s Service) List(ctx context.Context, scope Scope, cursor string, limit int) (core.Data, error) {
	when, id, err := pageKey(cursor)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, columns+`WHERE ($1::uuid IS NULL OR f.user_id=$1)
 AND ($2::timestamptz IS NULL OR (f.created_at,f.id)<($2,$3::uuid))
 AND `+deadline+`>now() ORDER BY f.created_at DESC,f.id DESC LIMIT $4`, scope.filter(), when, id, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []core.Data{}
	var last entry
	var next any
	for rows.Next() {
		if len(items) == limit {
			key := strconv.FormatInt(last.created.UnixMicro(), 10) + ":" + last.id
			next = base64.RawURLEncoding.EncodeToString([]byte(key))
			break
		}
		last, err = scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, last.view(scope.Owner))
	}
	return core.Data{"items": items, "next_cursor": next}, rows.Err()
}

// Screenshot is used only after verifying the browser owner's session.
func (s Service) Screenshot(ctx context.Context, id string) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.pool.QueryRow(ctx, `SELECT i.mime,i.content FROM tp_feedback_images i
 JOIN tp_feedback f ON i.feedback_id=f.id WHERE f.id=$1 AND `+deadline+`>now()`, id).Scan(&mime, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		err = missing
	}
	return mime, data, err
}

// state is the entire allowlist for processor writes, including 409.
func (f entry) state() core.Data {
	return core.Data{"id": f.id, "version": f.version, "status": f.status, "platform": f.payload["platform"],
		"module": f.payload["module"], "decision": f.decision, "task_id": f.task, "duplicate_of": f.parent, "has_draft": f.draft != nil}
}
