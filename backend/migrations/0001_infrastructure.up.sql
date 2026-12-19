-- One completed POST per actor and key. Store digests of the actor scope
-- (user, channel, AI connection), the key and the request, never raw keys.
CREATE TABLE tp_idempotency_keys (
    actor_scope bytea NOT NULL CHECK (octet_length(actor_scope) = 32),
    key_hash bytea NOT NULL CHECK (octet_length(key_hash) = 32),
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    response_status smallint NOT NULL CHECK (response_status BETWEEN 200 AND 599),
    response_body bytea,
    change_set_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '24 hours',
    PRIMARY KEY (actor_scope, key_hash),
    CHECK (expires_at = created_at + interval '24 hours')
);

CREATE INDEX tp_idempotency_keys_expiry ON tp_idempotency_keys (expires_at);
