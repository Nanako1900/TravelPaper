-- Independent of the book FK. Physical deletion may have to be retried
-- after a book, its trash and its held commands have been cascaded away.
CREATE TABLE tp_file_objects (
    id uuid PRIMARY KEY,
    book_id uuid NOT NULL,
    digest text NOT NULL CHECK (digest ~ '^[0-9a-f]{64}$'),
    status text NOT NULL CHECK (status IN ('writing', 'ready', 'deleting')),
    created_at timestamptz NOT NULL
);
CREATE INDEX tp_file_objects_expiry ON tp_file_objects (status, created_at);
CREATE INDEX tp_file_objects_book ON tp_file_objects (book_id);

CREATE TABLE tp_attachments PARTITION OF tp_entities FOR VALUES IN ('attachment');
ALTER TABLE tp_attachments
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT tp_attachments_object CHECK ((
        (data->>'_object')::uuid::text = data->>'_object'
        AND data->>'_digest' ~ '^[0-9a-f]{64}$'
        AND data->>'mime' IN ('image/png','image/jpeg','application/pdf')
        AND (data->>'size')::integer BETWEEN 1 AND 20971520
    ) IS TRUE),
    ADD CONSTRAINT tp_attachments_role CHECK ((
        (data->>'visibility' = CASE WHEN private_to IS NULL THEN 'book' ELSE 'private' END)
        AND CASE data->>'role'
            WHEN 'inbox' THEN private_to IS NOT NULL AND data->'target' = 'null'::jsonb
            WHEN 'receipt' THEN data#>>'{target,type}' = 'expense'
            WHEN 'voucher' THEN private_to IS NULL AND data#>>'{target,type}' IN ('item','booking')
            WHEN 'photo' THEN private_to IS NULL AND data#>>'{target,type}' IN ('item','day','book')
                AND data->>'mime' <> 'application/pdf' AND jsonb_typeof(data->'photo') = 'object'
            ELSE false
        END
    ) IS TRUE);
CREATE INDEX tp_attachments_object_refs ON tp_attachments (book_id, (data->>'_object'));
