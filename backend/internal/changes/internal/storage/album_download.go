package storage

import "time"

// The same statement validates every selected photo and issues a ticket.
// All reads use the current book, never an embedded object key or URL.
func (t *albumTx) Issue(ticket, session [32]byte, ids []string) (time.Time, error) {
	var expires time.Time
	err := t.tx.QueryRow(t.ctx, `INSERT INTO album_downloads(ticket_hash, book_id, user_id, session_hash, photo_ids)
    SELECT $1,$2,$3,$4,$5::uuid[] WHERE
    (SELECT count(*) FROM album_photos WHERE book_id=$2 AND id=ANY($5::uuid[]) AND state='ready')=cardinality($5::uuid[])
    RETURNING expires_at`, ticket[:], t.book, t.user, session[:], ids).Scan(&expires)
	return expires.UTC(), albumErr(err)
}

func (t *albumTx) Redeem(ticket, session [32]byte, head bool) ([]string, error) {
	const match = ` FROM album_downloads WHERE ticket_hash=$1 AND book_id=$2 AND user_id=$3 AND session_hash=$4
        AND expires_at>clock_timestamp()`
	query := "DELETE" + match + " RETURNING photo_ids::text[]"
	if head {
		query = "SELECT photo_ids::text[]" + match
	}
	var ids []string
	err := t.tx.QueryRow(t.ctx, query, ticket[:], t.book, t.user, session[:]).Scan(&ids)
	return ids, albumErr(err)
}
