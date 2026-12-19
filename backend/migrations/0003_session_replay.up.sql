-- Login and logout do not produce book changes. Keep just enough proof to
-- verify a retry without retaining a cookie, a CSRF proof or an account name.
CREATE TABLE tp_session_replays (
    scope_hash bytea NOT NULL CHECK (octet_length(scope_hash) = 32),
    key_hash bytea NOT NULL CHECK (octet_length(key_hash) = 32),
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    token_hash bytea NOT NULL CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '24 hours',
    PRIMARY KEY (scope_hash, key_hash)
);
CREATE INDEX tp_session_replays_expiry ON tp_session_replays (expires_at);
