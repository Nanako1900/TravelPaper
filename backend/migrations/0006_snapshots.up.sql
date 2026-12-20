ALTER TABLE tp_change_sets ADD COLUMN closed boolean NOT NULL DEFAULT false;

CREATE TABLE tp_pages PARTITION OF tp_entities FOR VALUES IN ('page');
ALTER TABLE tp_pages
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT tp_pages_shared CHECK (private_to IS NULL);

CREATE TABLE tp_journals PARTITION OF tp_entities FOR VALUES IN ('journal');
ALTER TABLE tp_journals
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT tp_journals_shared CHECK (private_to IS NULL),
    ADD CONSTRAINT tp_journals_member CHECK (tp_ledger_id(data->>'member_id')),
    ADD CONSTRAINT tp_journals_date CHECK ((data->>'date' ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$'
        AND pg_input_is_valid(data->>'date', 'date')) IS TRUE);
CREATE UNIQUE INDEX tp_journals_live_day ON tp_journals (book_id, (data->>'member_id'), (data->>'date'))
    WHERE deleted_at IS NULL;

-- One immutable JSON array per snapshot. Validate its book even for a
-- direct SQL insert. The application also checks the keys when decoding.
CREATE FUNCTION tp_snapshot_book(records jsonb, book uuid) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN CASE WHEN jsonb_typeof(records) = 'array' THEN
        NOT EXISTS (SELECT 1 FROM jsonb_array_elements(records) r
                    WHERE r->>'book_id' IS DISTINCT FROM book::text)
        ELSE false END;

-- The inverse of change_set_id is the group's optional pre_snapshot_id.
-- Retention can delete a snapshot without mutating the change history.
ALTER TABLE tp_change_sets ADD CONSTRAINT tp_change_sets_book_id UNIQUE (book_id, id);
ALTER TABLE tp_members ADD CONSTRAINT tp_members_book_key UNIQUE (book_id, entity_key);
CREATE TABLE tp_snapshots (
    id uuid PRIMARY KEY,
    book_id uuid NOT NULL REFERENCES tp_books (book_id) ON DELETE CASCADE,
    seq bigint GENERATED ALWAYS AS IDENTITY,
    kind text NOT NULL CHECK (kind IN ('auto_ai', 'auto_daily', 'auto_restore', 'auto_import', 'manual', 'final')),
    name text CHECK (name IS NULL OR kind IN ('manual', 'final')),
    created_by_member_id text,
    change_set_id uuid UNIQUE,
    local_day date NOT NULL,
    created_at timestamptz NOT NULL,
    records jsonb NOT NULL CONSTRAINT tp_snapshots_records CHECK (tp_snapshot_book(records, book_id)),
    CONSTRAINT tp_snapshots_ai CHECK (kind <> 'auto_ai' OR change_set_id IS NOT NULL),
    CONSTRAINT tp_snapshots_group FOREIGN KEY (book_id, change_set_id) REFERENCES tp_change_sets (book_id, id),
    CONSTRAINT tp_snapshots_member FOREIGN KEY (book_id, created_by_member_id)
        REFERENCES tp_members (book_id, entity_key) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (book_id, seq)
);
CREATE INDEX tp_snapshots_latest_final ON tp_snapshots (book_id, seq DESC) WHERE kind = 'final';

CREATE FUNCTION tp_snapshot_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'snapshot is immutable' USING ERRCODE = '23514', CONSTRAINT = 'tp_snapshots_immutable';
END
$$;
CREATE TRIGGER tp_snapshots_immutable BEFORE UPDATE ON tp_snapshots
    FOR EACH ROW EXECUTE FUNCTION tp_snapshot_immutable();

-- Hide summaries for groups containing a private operation, without
-- fetching operation bodies for ordinary baseline reads.
CREATE INDEX tp_operations_private ON tp_operations (change_set_id)
    WHERE before_data ? 'private_to' OR after_data ? 'private_to';
