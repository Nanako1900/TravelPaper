-- A held opening has no live book or member until approved. Its sole
-- storage is the ordinary pending operation list. Every other change set
-- still requires a book, and successful confirmation restores the FK.
ALTER TABLE tp_change_sets
    ADD COLUMN live_book_id uuid GENERATED ALWAYS AS (
        CASE WHEN via = 'mcp' AND status IN ('held', 'discarded')
              AND pending->0->>'Action' = 'create'
              AND pending->0->'After'->>'kind' = 'book'
              AND pending->0->'After'->>'key' = book_id::text
             THEN NULL ELSE book_id END
    ) STORED,
    ADD CONSTRAINT tp_change_sets_live_book_fk FOREIGN KEY (live_book_id)
        REFERENCES tp_books(book_id) ON DELETE CASCADE,
    DROP CONSTRAINT tp_change_sets_book_id_fkey;
CREATE UNIQUE INDEX tp_held_opening ON tp_change_sets (book_id)
    WHERE live_book_id IS NULL;
CREATE INDEX tp_openings_owner ON tp_change_sets (user_id, id)
    WHERE live_book_id IS NULL AND status = 'held';
