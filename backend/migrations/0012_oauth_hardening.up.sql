-- Older releases consumed the code without retaining a binding. Those
-- families continue to work and have no redemption proof to backfill.
ALTER TABLE tp_ai_connections
    ADD COLUMN source_code_hash bytea,
    ADD COLUMN source_challenge text,
    ADD COLUMN source_redirect_hash bytea,
    ADD CONSTRAINT tp_ai_connections_redemption CHECK (
        (source_code_hash IS NULL AND source_challenge IS NULL AND source_redirect_hash IS NULL)
        OR (source_code_hash IS NOT NULL AND octet_length(source_code_hash) = 32
            AND source_challenge IS NOT NULL AND source_challenge <> ''
            AND source_redirect_hash IS NOT NULL AND octet_length(source_redirect_hash) = 32)
    );
CREATE UNIQUE INDEX tp_ai_connections_source_code ON tp_ai_connections (source_code_hash)
    WHERE source_code_hash IS NOT NULL;

-- Keep the unused-client check bounded by indexed grant lookups.
CREATE INDEX tp_ai_connections_client ON tp_ai_connections (client_id);
CREATE INDEX tp_oauth_codes_client ON tp_oauth_codes (client_id);

-- Creating a book already requires write access. Clear only the redundant
-- flag, never upgrade the access level of an existing grant.
UPDATE tp_ai_connections SET can_create_books = false, version = version + 1, updated_at = now()
    WHERE access = 'read' AND can_create_books;
UPDATE tp_oauth_codes SET can_create_books = false WHERE access = 'read' AND can_create_books;
ALTER TABLE tp_ai_connections ADD CONSTRAINT tp_ai_connections_create_access
    CHECK (access = 'write' OR NOT can_create_books);
ALTER TABLE tp_oauth_codes ADD CONSTRAINT tp_oauth_codes_create_access
    CHECK (access = 'write' OR NOT can_create_books);
