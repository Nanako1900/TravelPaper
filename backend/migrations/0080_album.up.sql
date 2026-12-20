-- Album rows are deliberately outside tp_entities and its history.
CREATE TABLE album_photos (
    id uuid PRIMARY KEY,
    book_id uuid NOT NULL REFERENCES tp_books (book_id) ON DELETE CASCADE,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    uploaded_by_member_id uuid NOT NULL,
    -- A subsequent claimant of the same member name is not the uploader.
    uploaded_by_user_id uuid NOT NULL,
    filename text NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 255
        AND filename NOT IN ('.', '..') AND filename !~ '[[:cntrl:]/]' AND strpos(filename, chr(92)) = 0),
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
CREATE INDEX album_by_day ON album_photos (book_id, date, taken_at, created_at, id) WHERE state = 'ready';
CREATE INDEX album_by_item ON album_photos (book_id, item_id, date, taken_at, created_at, id) WHERE state = 'ready';
CREATE INDEX album_by_member ON album_photos (book_id, uploaded_by_member_id, date, taken_at, created_at, id) WHERE state = 'ready';
CREATE INDEX album_by_owner ON album_photos (book_id, uploaded_by_user_id, deleted_at, id) WHERE state = 'deleted';
CREATE INDEX album_unfinished ON album_photos (created_at) WHERE state = 'uploading';
CREATE INDEX album_expired ON album_photos (deleted_at) WHERE state = 'deleted';
CREATE INDEX album_pending ON album_photos (preview_after, id) WHERE state = 'ready' AND preview = 'pending';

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
