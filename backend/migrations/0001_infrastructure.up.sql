-- B0 infrastructure only. Business tables belong to B1 and later.
CREATE TABLE IF NOT EXISTS tp_idempotency_keys (
    id uuid PRIMARY KEY,
    scope text NOT NULL,
    idempotency_key text NOT NULL,
    response_status integer NOT NULL CHECK (response_status BETWEEN 100 AND 599),
    response_headers jsonb NOT NULL DEFAULT '{}'::jsonb,
    response_body jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (scope, idempotency_key)
);

CREATE INDEX IF NOT EXISTS tp_idempotency_keys_expires_at_idx
    ON tp_idempotency_keys (expires_at);
