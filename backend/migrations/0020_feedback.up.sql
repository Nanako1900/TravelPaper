-- Site-level data. Keep the tp_feedback* prefix in sync with backup exclusions.
CREATE TABLE tp_feedback (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES tp_users(id),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    status_at timestamptz NOT NULL,
    payload jsonb NOT NULL,
    status text NOT NULL CHECK (status IN ('received','asking','considering','planned','fixing','released','declined','closed')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    unread_since bigint,
    reopened boolean NOT NULL DEFAULT false,
    priority boolean NOT NULL DEFAULT false,
    exchanges integer NOT NULL DEFAULT 0 CHECK (exchanges BETWEEN 0 AND 10),
    decision text CHECK (decision IN ('fix','decline','ask')),
    task_id text,
    draft text CHECK (char_length(draft) BETWEEN 1 AND 300),
    duplicate_of uuid REFERENCES tp_feedback(id),
    fixed_in_build integer,
    fixed_in_commit text,
    CHECK (duplicate_of <> id)
);
CREATE INDEX tp_feedback_mine ON tp_feedback (user_id, created_at, id);
CREATE INDEX tp_feedback_all ON tp_feedback (created_at, id);
CREATE INDEX tp_feedback_followers ON tp_feedback (duplicate_of) WHERE duplicate_of IS NOT NULL;
CREATE INDEX tp_feedback_progress ON tp_feedback (status, status_at);
CREATE INDEX tp_feedback_expiry ON tp_feedback (updated_at);
CREATE INDEX tp_feedback_queue ON tp_feedback (priority DESC, ((payload->>'category') = 'bug') DESC, status_at, id)
    WHERE status = 'received' AND draft IS NULL AND duplicate_of IS NULL;

CREATE TABLE tp_feedback_events (
    feedback_id uuid NOT NULL REFERENCES tp_feedback(id) ON DELETE CASCADE,
    seq bigint GENERATED ALWAYS AS IDENTITY,
    occurred_at timestamptz NOT NULL,
    actor text NOT NULL CHECK (actor IN ('submitter','owner','processor','system')),
    kind text NOT NULL,
    old_status text,
    new_status text NOT NULL,
    visible boolean NOT NULL,
    PRIMARY KEY (feedback_id, seq)
);
CREATE TABLE tp_feedback_replies (
    feedback_id uuid NOT NULL,
    seq bigint NOT NULL,
    phrase text,
    body text,
    CHECK (num_nonnulls(phrase,body) = 1),
    PRIMARY KEY (feedback_id, seq),
    FOREIGN KEY (feedback_id, seq) REFERENCES tp_feedback_events ON DELETE CASCADE
);
CREATE TABLE tp_feedback_images (
    feedback_id uuid PRIMARY KEY REFERENCES tp_feedback(id) ON DELETE CASCADE,
    mime text NOT NULL CHECK (mime IN ('image/jpeg','image/png')),
    content bytea NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 10485760)
);
CREATE TABLE tp_feedback_keys (
    key_hash bytea PRIMARY KEY CHECK (octet_length(key_hash) = 32),
    feedback_id uuid UNIQUE REFERENCES tp_feedback(id),
    request_hash bytea CHECK (octet_length(request_hash) = 32),
    expires_at timestamptz NOT NULL,
    CHECK ((feedback_id IS NULL) = (request_hash IS NULL))
);
CREATE INDEX tp_feedback_keys_expiry ON tp_feedback_keys (expires_at);
CREATE TABLE tp_feedback_rate (
    user_id uuid NOT NULL,
    accepted_at timestamptz NOT NULL
);
CREATE INDEX tp_feedback_rate_user ON tp_feedback_rate (user_id, accepted_at);
CREATE INDEX tp_feedback_rate_expiry ON tp_feedback_rate (accepted_at);
CREATE TABLE tp_feedback_withdrawn (
    id uuid PRIMARY KEY,
    withdrawn_at timestamptz NOT NULL
);
CREATE INDEX tp_feedback_withdrawn_expiry ON tp_feedback_withdrawn (withdrawn_at);
