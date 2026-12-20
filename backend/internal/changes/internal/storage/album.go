package storage

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/jackc/pgx/v5"
)

type albumTx struct {
	ctx                context.Context
	tx                 pgx.Tx
	book, user, member string
}

func (r *repository) Album(ctx context.Context, q album.Scope, mode album.Access, fn func(album.Session) error) error {
	opts := pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}
	if mode != album.Read {
		opts = pgx.TxOptions{IsoLevel: pgx.ReadCommitted}
	}
	tx, err := r.pool.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if mode == album.Write {
		if err = lockBook(ctx, tx, q.Book); err != nil {
			return err
		}
	}
	t := &albumTx{ctx: ctx, tx: tx, book: q.Book, user: q.Actor.UserID}
	v, err := t.authorize(q.Actor, mode == album.Write)
	if err != nil {
		return err
	}
	if err = fn(v); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (t *albumTx) authorize(actor core.Actor, write bool) (album.Session, error) {
	var archived bool
	v := album.Session{Tx: t}
	var m core.Record
	err := t.tx.QueryRow(t.ctx, `SELECT b.data->>'start_date',b.data->>'end_date',b.data->>'timezone',
 coalesce((b.data->>'archived')::boolean,false),m.entity_key,m.data
 FROM tp_books b JOIN tp_members m USING(book_id) WHERE b.book_id=$1 AND b.deleted_at IS NULL
 AND m.deleted_at IS NULL AND m.data->>'status'='active' AND m.data->>'_user_id'=$2`, t.book, t.user).
		Scan(&v.Start, &v.End, &v.Zone, &archived, &m.ID, &m.Data)
	if err != nil {
		return v, albumErr(err)
	}
	m.Kind = "member"
	m.BookID = t.book
	v.Actor, err = core.Authorize(actor, core.Access{BookID: t.book, Write: write, HumanOnly: write, Archived: archived}, []core.Record{m})
	t.member = v.Actor.MemberID
	return v, err
}

func albumErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return &core.Error{Code: core.NotFound}
	}
	return err
}

const photoCols = `p.id::text,p.book_id::text,p.version,p.uploaded_by_member_id::text,p.uploaded_by_user_id::text,
 p.filename,p.mime,p.size,p.sha256,p.taken_at,p.taken_at_source,to_char(p.date,'YYYY-MM-DD'),p.item_id::text,
 p.width,p.height,p.preview,p.state,p.deleted_at,p.created_at,p.updated_at,p.updated_by_member_id::text,
 p.auto_date,p.received_at IS NOT NULL,p.needs_client_preview`
const photoFrom = `SELECT ` + photoCols + `,coalesce(m.data->>'name',''),coalesce(i.data->>'title','')
 FROM album_photos p LEFT JOIN tp_members m ON m.book_id=p.book_id AND m.entity_key=p.uploaded_by_member_id::text
 LEFT JOIN tp_items i ON i.book_id=p.book_id AND i.entity_key=p.item_id::text AND i.deleted_at IS NULL
 WHERE p.book_id=$1 AND (p.deleted_at IS NULL OR p.deleted_at>now()-interval '720 hours')
 AND (p.state!='uploading' OR p.created_at>now()-interval '24 hours')`

func scanPhoto(row pgx.Row) (album.Photo, error) {
	var p album.Photo
	err := row.Scan(&p.ID, &p.Book, &p.Version, &p.Member, &p.User, &p.Filename, &p.MIME, &p.Size, &p.Hash, &p.Taken, &p.Source, &p.Date, &p.Item,
		&p.Width, &p.Height, &p.Preview, &p.State, &p.Deleted, &p.Created, &p.Updated, &p.By, &p.Auto, &p.Received, &p.NeedsClientPreview, &p.Name, &p.Title)
	p.Created = p.Created.UTC()
	p.Updated = p.Updated.UTC()
	if p.Taken != nil {
		*p.Taken = p.Taken.UTC()
	}
	if p.Deleted != nil {
		*p.Deleted = p.Deleted.UTC()
	}
	return p, err
}

func (t *albumTx) Photo(id string) (album.Photo, error) {
	p, err := scanPhoto(t.tx.QueryRow(t.ctx, photoFrom+" AND p.id=$2", t.book, id))
	return p, albumErr(err)
}
func (t *albumTx) Duplicate(hash string) (album.Photo, bool, error) {
	// Re-registration after expiry must not wait for the hourly sweep.
	_, err := t.tx.Exec(t.ctx, `DELETE FROM album_photos WHERE book_id=$1 AND uploaded_by_user_id=$2 AND sha256=$3 AND (`+albumExpired+`)`, t.book, t.user, hash)
	if err != nil {
		return album.Photo{}, false, err
	}
	p, err := scanPhoto(t.tx.QueryRow(t.ctx, photoFrom+" AND p.uploaded_by_user_id=$2 AND p.sha256=$3", t.book, t.user, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, false, nil
	}
	return p, err == nil, err
}
func (t *albumTx) Used() (int64, error) {
	var n int64
	err := t.tx.QueryRow(t.ctx, "SELECT coalesce((SELECT used_bytes FROM album_usage WHERE book_id=$1),0)", t.book).Scan(&n)
	return n, err
}
func (t *albumTx) Insert(p album.Photo) (album.Photo, error) {
	id := core.NewID()
	_, err := t.tx.Exec(t.ctx, `INSERT INTO album_photos(id,book_id,uploaded_by_member_id,uploaded_by_user_id,
 updated_by_member_id,filename,size,sha256,taken_at,taken_at_source,date,item_id,auto_date,needs_client_preview)
 VALUES($1,$2,$3,$4,$3,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, id, t.book, t.member, t.user, p.Filename, p.Size, p.Hash, p.Taken, p.Source, p.Date, p.Item, p.Auto, p.NeedsClientPreview)
	if err != nil {
		return p, err
	}
	return t.Photo(id)
}
func (t *albumTx) Update(p album.Photo) (album.Photo, error) {
	tag, err := t.tx.Exec(t.ctx, `UPDATE album_photos SET version=version+CASE WHEN $7='uploading' THEN 0 ELSE 1 END,updated_at=clock_timestamp(),updated_by_member_id=$3,
 date=$4,item_id=$5,auto_date=$6,state=$7,deleted_at=CASE WHEN $7='deleted' THEN now() END,
 mime=$8,taken_at=$9,taken_at_source=$10,received_at=coalesce(received_at,CASE WHEN $11 THEN now() END),
 needs_client_preview=$13, completed_at=coalesce(completed_at,CASE WHEN $7='ready' THEN now() END)
 WHERE book_id=$1 AND id=$2 AND version=$12`, t.book, p.ID, t.member, p.Date, p.Item, p.Auto, p.State, p.MIME, p.Taken, p.Source, p.Received, p.Version, p.NeedsClientPreview)
	if err != nil {
		return p, err
	}
	if tag.RowsAffected() != 1 {
		return p, albumErr(pgx.ErrNoRows)
	}
	return t.Photo(p.ID)
}
func (t *albumTx) Cancel(id string) error {
	tag, err := t.tx.Exec(t.ctx, `DELETE FROM album_photos WHERE id=$1 AND book_id=$2 AND uploaded_by_user_id=$3 AND state='uploading'`, id, t.book, t.user)
	if err == nil && tag.RowsAffected() != 1 {
		return albumErr(pgx.ErrNoRows)
	}
	return err
}

func (t *albumTx) ItemDate(id string) (string, error) {
	var date string
	err := t.tx.QueryRow(t.ctx, `SELECT data->>'date' FROM tp_items WHERE book_id=$1 AND entity_key=$2 AND deleted_at IS NULL`, t.book, id).Scan(&date)
	return date, albumErr(err)
}

func (t *albumTx) RecordUpload(p album.Photo) error {
	_, err := t.tx.Exec(t.ctx, `WITH recent AS (SELECT id FROM album_activity WHERE book_id=$1 AND member_id=$2
 AND date IS NOT DISTINCT FROM $3::date AND item_id IS NOT DISTINCT FROM $4::uuid
 AND last_uploaded_at>=clock_timestamp()-interval '10 minutes' ORDER BY last_uploaded_at DESC LIMIT 1)
 INSERT INTO album_activity(id,book_id,member_id,date,item_id,count,last_uploaded_at)
 VALUES(coalesce((SELECT id FROM recent),$5),$1,$2,$3,$4,1,clock_timestamp())
 ON CONFLICT(id) DO UPDATE SET count=album_activity.count+1,last_uploaded_at=excluded.last_uploaded_at`,
		t.book, p.Member, p.Date, p.Item, core.NewID())
	return err
}

func (t *albumTx) Summary() (core.Data, error) {
	used, err := t.Used()
	if err != nil {
		return nil, err
	}
	rows, err := t.tx.Query(t.ctx, `SELECT grouping(date,item_id,uploaded_by_member_id),to_char(date,'YYYY-MM-DD'),item_id::text,
 uploaded_by_member_id::text,count(*) FROM album_photos WHERE book_id=$1 AND state='ready'
 GROUP BY GROUPING SETS ((date),(item_id),(uploaded_by_member_id),()) ORDER BY 1,2,3,4`, t.book)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var dates, items, members = []core.Data{}, []core.Data{}, []core.Data{}
	var total, unsorted int64
	for rows.Next() {
		var group int
		var date, item, member *string
		var n int64
		if err = rows.Scan(&group, &date, &item, &member, &n); err != nil {
			return nil, err
		}
		switch group {
		case 7:
			total = n
		case 3:
			if date == nil {
				unsorted = n
			} else {
				dates = append(dates, core.Data{"date": *date, "count": n})
			}
		case 5:
			if item != nil {
				items = append(items, core.Data{"item_id": *item, "count": n})
			}
		case 6:
			members = append(members, core.Data{"member_id": member, "count": n})
		}
	}
	return core.Data{"used_bytes": used, "total": total, "unsorted": unsorted, "by_date": dates, "by_item": items, "by_member": members}, rows.Err()
}

func (t *albumTx) List(f album.Filter) ([]album.Photo, error) {
	const filters = ` AND (($2 AND p.state='deleted' AND p.uploaded_by_user_id=$3) OR (NOT $2 AND p.state='ready'))
 AND ($4::date IS NULL OR p.date=$4) AND ($5::uuid IS NULL OR p.item_id=$5)
 AND ($6::uuid IS NULL OR p.uploaded_by_member_id=$6) AND (NOT $7 OR p.date IS NULL)
 AND ($8::uuid[] IS NULL OR p.id=ANY($8))`
	args := []any{t.book, f.Deleted, t.user, nullable(f.Date), nullable(f.Item), nullable(f.Member), f.Unsorted, f.IDs}
	next := ""
	if f.Cursor != "" {
		p, err := scanPhoto(t.tx.QueryRow(t.ctx, photoFrom+filters+" AND p.id=$9", append(args, f.Cursor)...))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, core.Invalid("cursor")
		}
		if err != nil {
			return nil, err
		}
		next = ` AND (coalesce(p.date,'infinity'),coalesce(p.taken_at,'infinity'),p.created_at,p.id)>
 (coalesce($9::date,'infinity'),coalesce($10::timestamptz,'infinity'),$11,$12)`
		args = append(args, p.Date, p.Taken, p.Created, p.ID)
	}
	order := " ORDER BY p.date,p.taken_at,p.created_at,p.id"
	if f.Limit > 0 {
		order += " LIMIT " + strconv.Itoa(f.Limit+1)
	}
	rows, err := t.tx.Query(t.ctx, photoFrom+filters+next+order, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (album.Photo, error) { return scanPhoto(r) })
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (t *albumTx) Activity(cursor string, limit int) ([]core.Data, error) {
	var stamp *time.Time
	if cursor != "" {
		err := t.tx.QueryRow(t.ctx, "SELECT last_uploaded_at FROM album_activity WHERE book_id=$1 AND id=$2", t.book, cursor).Scan(&stamp)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, core.Invalid("cursor")
		}
		if err != nil {
			return nil, err
		}
	}
	rows, err := t.tx.Query(t.ctx, `SELECT id::text,member_id::text,to_char(date,'YYYY-MM-DD'),item_id::text,count,last_uploaded_at
 FROM album_activity WHERE book_id=$1 AND ($2::timestamptz IS NULL OR (last_uploaded_at,id)<($2,$3))
 ORDER BY last_uploaded_at DESC,id DESC LIMIT $4`, t.book, stamp, nullable(cursor), limit+1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (core.Data, error) {
		var id, member string
		var date, item *string
		var count int
		var at time.Time
		err := row.Scan(&id, &member, &date, &item, &count, &at)
		return core.Data{"id": id, "member_id": member, "date": date, "item_id": item, "count": count, "last_uploaded_at": at.UTC()}, err
	})
}
