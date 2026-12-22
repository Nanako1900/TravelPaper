-- Native login is independent of both the browser cookie jar and AI grants.
CREATE TABLE tp_app_codes (
    code_hash bytea PRIMARY KEY CHECK (octet_length(code_hash) = 32),
    user_id uuid NOT NULL REFERENCES tp_users (id) ON DELETE CASCADE,
    client text NOT NULL CHECK (client = 'ios'),
    redirect_uri text NOT NULL CHECK (length(redirect_uri) BETWEEN 1 AND 512),
    challenge text NOT NULL CHECK (length(challenge) = 43),
    expires_at timestamptz NOT NULL
);
CREATE INDEX tp_app_codes_expiry ON tp_app_codes (expires_at);

CREATE TABLE tp_app_sessions (
    id uuid PRIMARY KEY,
    token_hash bytea UNIQUE NOT NULL CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES tp_users (id) ON DELETE CASCADE,
    client text NOT NULL CHECK (client = 'ios'),
    device_name text NOT NULL CHECK (length(device_name) BETWEEN 1 AND 64),
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    -- A proven replay can invalidate the session even after the code is gone.
    -- Development sessions have no corresponding code.
    source_code_hash bytea UNIQUE CHECK (octet_length(source_code_hash) = 32),
    source_challenge text CHECK (length(source_challenge) = 43),
    CHECK ((source_code_hash IS NULL) = (source_challenge IS NULL))
);
CREATE INDEX tp_app_sessions_expiry ON tp_app_sessions (expires_at);
CREATE INDEX tp_app_sessions_user ON tp_app_sessions (user_id, created_at DESC, id DESC);
