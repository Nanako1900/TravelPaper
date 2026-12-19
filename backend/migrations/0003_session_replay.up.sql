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

-- Even a no-op POST with no change set belongs to its original member.
ALTER TABLE tp_idempotency_keys ADD COLUMN member_id uuid;
UPDATE tp_idempotency_keys k SET member_id = g.member_id
    FROM tp_change_sets g WHERE k.change_set_id = g.id;
