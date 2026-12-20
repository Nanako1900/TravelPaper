-- Album rows are deliberately outside tp_entities and its history.
CREATE TABLE album_photos (
    id uuid PRIMARY KEY,
    book_id uuid NOT NULL REFERENCES tp_books (book_id) ON DELETE CASCADE,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    uploaded_by_member_id uuid NOT NULL,
    -- A subsequent claimant of the same member name is not the uploader.
    uploaded_by_user_id uuid NOT NULL,
    filename text NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 255
        AND filename NOT IN ('.', '..') AND filename !~ '[[:cntrl:]/]' AND strpos(filename, chr(92)) = 0
        -- Unicode Cf ranges, including bidi overrides and zero-width controls.
        AND filename COLLATE "C" !~ U&'[\00AD\0600-\0605\061C\06DD\070F\0890-\0891\08E2\180E\200B-\200F\202A-\202E\2060-\2064\2066-\206F\FEFF\FFF9-\FFFB\+0110BD\+0110CD\+013430-\+01343F\+01BCA0-\+01BCA3\+01D173-\+01D17A\+0E0001\+0E0020-\+0E007F]'),
    mime text NOT NULL DEFAULT 'application/octet-stream',
    size bigint NOT NULL CHECK (size > 0),
    sha256 text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    taken_at timestamptz,
    taken_at_source text NOT NULL DEFAULT 'none' CHECK (taken_at_source IN ('embedded', 'client', 'none')),
    date date,
    item_id uuid,
    auto_date boolean NOT NULL DEFAULT true,
    width integer CHECK (width > 0),
    height integer CHECK (height > 0),
    preview text NOT NULL DEFAULT 'pending' CHECK (preview IN ('pending', 'ready', 'none')),
    needs_client_preview boolean NOT NULL DEFAULT false,
    client_only boolean NOT NULL DEFAULT false,
    preview_attempts integer NOT NULL DEFAULT 0 CHECK (preview_attempts >= 0),
    preview_after timestamptz NOT NULL DEFAULT now(),
    state text NOT NULL DEFAULT 'uploading' CHECK (state IN ('uploading', 'ready', 'deleted')),
    received_at timestamptz,
    completed_at timestamptz,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by_member_id uuid NOT NULL,
    UNIQUE (book_id, uploaded_by_user_id, sha256),
    CHECK ((taken_at IS NULL) = (taken_at_source = 'none')),
    CHECK (item_id IS NULL OR (date IS NOT NULL AND NOT auto_date)),
    CHECK ((width IS NULL) = (height IS NULL)),
    CHECK ((state = 'deleted') = (deleted_at IS NOT NULL)),
    CHECK ((state = 'uploading') = (completed_at IS NULL)),
    CHECK (completed_at IS NULL OR received_at IS NOT NULL)
);

-- NULL dates and NULL capture times sort last. The first index also
-- covers the unsorted filter (date IS NULL) and single-day listings.
CREATE INDEX album_by_day ON album_photos (book_id, coalesce(date,'infinity'::date), coalesce(taken_at,'infinity'::timestamptz), created_at, id) WHERE state = 'ready';
CREATE INDEX album_by_item ON album_photos (book_id, item_id, coalesce(date,'infinity'::date), coalesce(taken_at,'infinity'::timestamptz), created_at, id) WHERE state = 'ready';
CREATE INDEX album_by_member ON album_photos (book_id, uploaded_by_member_id, coalesce(date,'infinity'::date), coalesce(taken_at,'infinity'::timestamptz), created_at, id) WHERE state = 'ready';
CREATE INDEX album_by_owner ON album_photos (book_id, uploaded_by_user_id, deleted_at, id) WHERE state = 'deleted';
CREATE INDEX album_reservations ON album_photos (book_id, uploaded_by_user_id, created_at) INCLUDE (size) WHERE state = 'uploading';
CREATE INDEX album_unfinished ON album_photos (created_at) WHERE state = 'uploading';
CREATE INDEX album_expired ON album_photos (deleted_at) WHERE state = 'deleted';
CREATE INDEX album_pending ON album_photos (preview_after, id) WHERE state = 'ready' AND preview = 'pending';

-- The writer holds the book lock over the quota check and INSERT.
-- A reservation survives soft deletion. Cancellation, expiry and hard
-- deletion release it in the same transaction as the row deletion.
CREATE TABLE album_usage (
    book_id uuid PRIMARY KEY REFERENCES tp_books (book_id) ON DELETE CASCADE,
    used_bytes bigint NOT NULL CHECK (used_bytes >= 0)
);
CREATE FUNCTION album_reserve() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO album_usage (book_id, used_bytes) VALUES (NEW.book_id, NEW.size)
        ON CONFLICT (book_id) DO UPDATE SET used_bytes = album_usage.used_bytes + EXCLUDED.used_bytes;
    RETURN NEW;
END;
$$;
CREATE TRIGGER album_after_insert AFTER INSERT ON album_photos
    FOR EACH ROW EXECUTE FUNCTION album_reserve();

-- Browser-native GET downloads. Neither the ticket nor the session
-- credential is stored in plaintext. An expired row is never valid.
CREATE TABLE album_downloads (
    ticket_hash bytea PRIMARY KEY CHECK (octet_length(ticket_hash) = 32),
    book_id uuid NOT NULL REFERENCES tp_books (book_id) ON DELETE CASCADE,
    user_id uuid NOT NULL,
    session_hash bytea NOT NULL CHECK (octet_length(session_hash) = 32),
    photo_ids uuid[] NOT NULL CHECK (cardinality(photo_ids) BETWEEN 1 AND 10000),
    expires_at timestamptz NOT NULL DEFAULT (now() + interval '5 minutes')
);
CREATE INDEX album_downloads_expiry ON album_downloads (expires_at);
CREATE INDEX album_downloads_owner ON album_downloads (user_id, expires_at);

-- Short renewable leases serialize account ZIPs and individual photo writes
-- without reserving a database connection during a network transfer.
CREATE TABLE album_leases (
    resource text PRIMARY KEY,
    holder uuid NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX album_leases_expiry ON album_leases (expires_at);

-- Durable garbage queue, including objects orphaned by a book purge.
-- Names are derived only from these identifiers, never from filenames.
CREATE TABLE album_cleanup (
    book_id uuid NOT NULL,
    photo_id uuid PRIMARY KEY,
    retry_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX album_cleanup_due ON album_cleanup (retry_at);
CREATE FUNCTION album_enqueue_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE album_usage SET used_bytes = used_bytes - OLD.size WHERE book_id = OLD.book_id;
    INSERT INTO album_cleanup (book_id, photo_id) VALUES (OLD.book_id, OLD.id)
        ON CONFLICT DO NOTHING;
    RETURN OLD;
END;
$$;
CREATE TRIGGER album_after_delete AFTER DELETE ON album_photos
    FOR EACH ROW EXECUTE FUNCTION album_enqueue_cleanup();

-- Capture the destination at completion, independent of later edits.
CREATE TABLE album_activity (
    id uuid PRIMARY KEY,
    book_id uuid NOT NULL REFERENCES tp_books (book_id) ON DELETE CASCADE,
    member_id uuid NOT NULL,
    date date,
    item_id uuid,
    count integer NOT NULL CHECK (count > 0),
    last_uploaded_at timestamptz NOT NULL,
    CHECK (item_id IS NULL OR date IS NOT NULL)
);
CREATE INDEX album_recent ON album_activity (book_id, last_uploaded_at DESC, id DESC);
CREATE INDEX album_window ON album_activity (book_id, member_id, last_uploaded_at DESC);
