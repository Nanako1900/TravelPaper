package feedback

import (
	"context"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Queue never joins accounts or loads images. Only submitter replies are
// useful to the reader; neither private events nor draft text are selected.
func (s Service) Queue(ctx context.Context) (core.Data, error) {
	rows, err := s.pool.Query(ctx, `SELECT f.id::text,f.created_at,f.payload,
 EXISTS (SELECT 1 FROM tp_feedback_images WHERE feedback_id=f.id),
 ARRAY(SELECT r.body FROM tp_feedback_replies r JOIN tp_feedback_events e USING(feedback_id,seq)
 WHERE r.feedback_id=f.id AND e.actor='submitter' AND e.visible AND r.body IS NOT NULL ORDER BY seq)
 FROM tp_feedback f WHERE f.status='received' AND f.duplicate_of IS NULL AND f.draft IS NULL
 AND `+deadline+`>now()
 ORDER BY f.priority DESC, (f.payload->>'category'='bug') DESC,f.status_at,f.id LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []core.Data{}
	for rows.Next() {
		var id string
		var created time.Time
		var payload []byte
		var picture bool
		var replies []string
		if err = rows.Scan(&id, &created, &payload, &picture, &replies); err != nil {
			return nil, err
		}
		var d core.Data
		if err = core.Decode(payload, &d); err != nil {
			return nil, err
		}
		out := d.Pick("category", "text", "page_type", "module", "point", "platform", "client_version", "build", "os_version", "theme", "font_size", "online")
		out["recent_error"] = nil
		if hint := core.Object(d["recent_error"]); hint != nil {
			out["recent_error"] = hint.Pick("code", "path_template")
		}
		out["id"], out["created_at"], out["has_screenshot"], out["replies"] = id, created.UTC(), picture, replies
		items = append(items, out)
	}
	return core.Data{"items": items}, rows.Err()
}

// States reads only processor fields. Expired rows count as withdrawn even
// between the retention deadline and the next physical cleanup.
func (s Service) States(ctx context.Context, cursor string, limit int) (core.Data, error) {
	if cursor != "" && !core.ValidID(cursor) {
		return nil, core.Invalid("cursor")
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text, withdrawn, status, version, platform, module, decision, task_id, duplicate_of::text, has_draft
 FROM (
 SELECT f.id, `+deadline+`<=now() AS withdrawn, f.status,f.version,f.payload->>'platform' AS platform,
 f.payload->>'module' AS module,f.decision,f.task_id,f.duplicate_of,f.draft IS NOT NULL AS has_draft
 FROM tp_feedback f WHERE `+deadline+`>now()-interval '720 hours'
 UNION ALL
 SELECT id,true,'',0,'',NULL,NULL,NULL,NULL,false FROM tp_feedback_withdrawn
 WHERE withdrawn_at>now()-interval '720 hours'
 ) AS page WHERE id>COALESCE(NULLIF($1,'')::uuid,'00000000-0000-0000-0000-000000000000'::uuid)
 ORDER BY page.id LIMIT $2`, cursor, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, withdrawn := []core.Data{}, []string{}
	var next any
	var last string
	for rows.Next() {
		if len(items)+len(withdrawn) == limit {
			next = last
			break
		}
		var f entry
		var gone, draft bool
		var platform string
		var module *string
		if err = rows.Scan(&f.id, &gone, &f.status, &f.version, &platform, &module, &f.decision, &f.task, &f.parent, &draft); err != nil {
			return nil, err
		}
		last = f.id
		if gone {
			withdrawn = append(withdrawn, f.id)
			continue
		}
		f.payload = core.Data{"platform": platform, "module": module}
		item := f.state()
		item["has_draft"] = draft
		items = append(items, item)
	}
	return core.Data{"items": items, "withdrawn_ids": withdrawn, "next_cursor": next}, rows.Err()
}
