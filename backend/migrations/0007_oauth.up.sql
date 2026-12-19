-- Public client registrations carry no secret. Every grant is for this site's
-- MCP resource and is independent of the provider used for website login.
CREATE TABLE tp_oauth_clients (
    id uuid PRIMARY KEY,
    client_name text NOT NULL CHECK (client_name <> ''),
    redirect_uris text[] NOT NULL CHECK (cardinality(redirect_uris) > 0),
    refresh boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- A pending grant is not a connection. Exchange consumes it atomically.
CREATE TABLE tp_oauth_codes (
    code_hash bytea PRIMARY KEY CHECK (octet_length(code_hash) = 32),
    user_id uuid NOT NULL REFERENCES tp_users (id) ON DELETE CASCADE,
    client_id uuid NOT NULL REFERENCES tp_oauth_clients (id) ON DELETE CASCADE,
    redirect_uri text NOT NULL CHECK (redirect_uri <> ''),
    challenge text NOT NULL CHECK (challenge <> ''),
    scope text NOT NULL CHECK (scope IN ('mcp', 'mcp offline_access')),
    book_ids uuid[] NOT NULL,
    access text NOT NULL CHECK (access IN ('read', 'write')),
    can_create_books boolean NOT NULL,
    hold_changes boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX tp_oauth_codes_expiry ON tp_oauth_codes (expires_at);

-- One connection is one token family. Removing it also revokes every
-- outstanding token, without touching the attribution of historical changes.
CREATE TABLE tp_ai_connections (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES tp_users (id) ON DELETE CASCADE,
    client_id uuid NOT NULL REFERENCES tp_oauth_clients (id) ON DELETE CASCADE,
    scope text NOT NULL CHECK (scope IN ('mcp', 'mcp offline_access')),
    book_ids uuid[] NOT NULL,
    access text NOT NULL CHECK (access IN ('read', 'write')),
    can_create_books boolean NOT NULL,
    hold_changes boolean NOT NULL,
    last_used_at timestamptz,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX tp_ai_connections_owner ON tp_ai_connections (user_id, created_at DESC, id DESC);
CREATE INDEX tp_ai_connections_expiry ON tp_ai_connections (expires_at);

-- Keep consumed refresh digests for replay detection until the family ends.
CREATE TABLE tp_oauth_tokens (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    connection_id uuid NOT NULL REFERENCES tp_ai_connections (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('access', 'refresh')),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at timestamptz CHECK (used_at IS NULL OR kind = 'refresh')
);
CREATE INDEX tp_oauth_tokens_connection ON tp_oauth_tokens (connection_id);
CREATE UNIQUE INDEX tp_oauth_tokens_current_refresh ON tp_oauth_tokens (connection_id)
    WHERE kind = 'refresh' AND used_at IS NULL;
CREATE INDEX tp_oauth_tokens_expiry ON tp_oauth_tokens (expires_at) WHERE kind = 'access';
