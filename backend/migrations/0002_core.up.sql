-- Login data is separate from book history. Provider tokens never land here.
CREATE TABLE tp_users (
    id uuid PRIMARY KEY,
    provider text NOT NULL,
    subject text NOT NULL,
    display_name text NOT NULL,
    avatar_url text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject)
);

CREATE TABLE tp_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES tp_users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX tp_sessions_expiry ON tp_sessions (expires_at);
CREATE INDEX tp_sessions_user ON tp_sessions (user_id);

CREATE TABLE tp_login_states (
    state_hash bytea PRIMARY KEY CHECK (octet_length(state_hash) = 32),
    browser_hash bytea NOT NULL CHECK (octet_length(browser_hash) = 32),
    verifier text NOT NULL,
    return_to text NOT NULL DEFAULT '/',
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX tp_login_states_expiry ON tp_login_states (expires_at);

CREATE TABLE tp_entities (
    book_id uuid NOT NULL,
    kind text NOT NULL,
    entity_key text NOT NULL CHECK (entity_key <> ''),
    version bigint NOT NULL CHECK (version >= 1),
    data jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    updated_by_member_id uuid NOT NULL,
    private_to uuid,
    deleted_at timestamptz,
    PRIMARY KEY (book_id, kind, entity_key)
) PARTITION BY LIST (kind);
CREATE INDEX tp_entities_deleted ON tp_entities (deleted_at, book_id) WHERE deleted_at IS NOT NULL;

CREATE TABLE tp_books PARTITION OF tp_entities FOR VALUES IN ('book');
ALTER TABLE tp_books ADD UNIQUE (book_id), ADD CHECK (entity_key = book_id::text);

-- Book creation can emit either the book or its first member first.
CREATE TABLE tp_members PARTITION OF tp_entities FOR VALUES IN ('member');
ALTER TABLE tp_members
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CHECK ((data->>'status' IN ('active', 'left', 'removed')) IS TRUE),
    ADD CHECK ((char_length(data->>'name') BETWEEN 1 AND 20) IS TRUE),
    ADD CHECK (((data->>'order')::integer >= 1) IS TRUE);
CREATE UNIQUE INDEX tp_members_binding ON tp_members ((data->>'_user_id'), book_id)
    WHERE deleted_at IS NULL AND data->>'status' = 'active' AND data->>'_user_id' <> '';
CREATE UNIQUE INDEX tp_members_name ON tp_members (book_id, (data->>'name'))
    WHERE deleted_at IS NULL AND data->>'status' = 'active';
CREATE UNIQUE INDEX tp_members_order ON tp_members (book_id, ((data->>'order')::integer));

CREATE TABLE tp_days PARTITION OF tp_entities FOR VALUES IN ('day');
ALTER TABLE tp_days
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CHECK (entity_key ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$');
CREATE TABLE tp_items PARTITION OF tp_entities FOR VALUES IN ('item');
ALTER TABLE tp_items ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE tp_legs PARTITION OF tp_entities FOR VALUES IN ('leg');
ALTER TABLE tp_legs
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CHECK (data->>'date' IS NOT NULL),
    ADD CHECK (data->>'from_item_id' IS NOT NULL OR data->>'to_item_id' IS NOT NULL);
-- NULL represents the overnight stay and must participate in uniqueness.
CREATE UNIQUE INDEX tp_legs_endpoints ON tp_legs
    (book_id, (data->>'date'), (data->>'from_item_id'), (data->>'to_item_id'))
    NULLS NOT DISTINCT WHERE deleted_at IS NULL;
CREATE TABLE tp_bookings PARTITION OF tp_entities FOR VALUES IN ('booking');
ALTER TABLE tp_bookings ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE tp_invites PARTITION OF tp_entities FOR VALUES IN ('invite');
ALTER TABLE tp_invites
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CHECK ((data->>'enabled' IN ('true', 'false')) IS TRUE),
    ADD CHECK (data->>'enabled' <> 'true' OR coalesce(data->>'_digest', '') <> '');
CREATE UNIQUE INDEX tp_invites_book ON tp_invites (book_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX tp_invites_digest ON tp_invites ((data->>'_digest'))
    WHERE deleted_at IS NULL AND data->>'enabled' = 'true';

CREATE TABLE tp_change_sets (
    id uuid PRIMARY KEY,
    book_id uuid NOT NULL REFERENCES tp_books (book_id) ON DELETE CASCADE,
    user_id uuid NOT NULL,
    member_id uuid NOT NULL,
    via text NOT NULL CHECK (via IN ('web', 'mcp')),
    ai_connection_id uuid,
    client_name text,
    summary text,
    status text NOT NULL CHECK (status IN ('applied', 'held', 'discarded', 'reverted', 'partially_reverted')),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    pending jsonb,
    CHECK (pending IS NULL OR (status IN ('held', 'discarded') AND jsonb_typeof(pending) = 'array')),
    CHECK (status <> 'held' OR pending IS NOT NULL)
);
CREATE INDEX tp_change_sets_history ON tp_change_sets (book_id, created_at DESC, id DESC);

CREATE TABLE tp_operations (
    id uuid PRIMARY KEY,
    change_set_id uuid NOT NULL REFERENCES tp_change_sets (id) ON DELETE CASCADE,
    seq integer NOT NULL CHECK (seq BETWEEN 1 AND 10000),
    kind text NOT NULL,
    entity_key text NOT NULL,
    action text NOT NULL CHECK (action IN ('create', 'update', 'delete', 'move')),
    before_data jsonb CHECK (jsonb_typeof(before_data) = 'object'),
    after_data jsonb NOT NULL CHECK (jsonb_typeof(after_data) = 'object'),
    before_version bigint NOT NULL CHECK (before_version >= 0),
    after_version bigint NOT NULL CHECK (after_version = before_version + 1),
    fields jsonb NOT NULL CHECK (jsonb_typeof(fields) = 'array'),
    CHECK ((before_data IS NULL) = (before_version = 0)),
    UNIQUE (change_set_id, seq)
);

CREATE TABLE tp_reversals (
    original_op_id uuid PRIMARY KEY REFERENCES tp_operations (id) ON DELETE CASCADE,
    inverse_op_id uuid NOT NULL UNIQUE REFERENCES tp_operations (id) ON DELETE CASCADE,
    CHECK (original_op_id <> inverse_op_id)
);

CREATE TABLE tp_trash (
    id uuid PRIMARY KEY,
    book_id uuid NOT NULL,
    kind text NOT NULL,
    entity_key text NOT NULL,
    deleted_version bigint NOT NULL CHECK (deleted_version >= 1),
    deleted_by_member_id uuid NOT NULL,
    deleted_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at = deleted_at + interval '720 hours'),
    FOREIGN KEY (book_id, kind, entity_key) REFERENCES tp_entities (book_id, kind, entity_key) ON DELETE CASCADE,
    UNIQUE (book_id, kind, entity_key, deleted_version)
);
CREATE INDEX tp_trash_expiry ON tp_trash (expires_at);
