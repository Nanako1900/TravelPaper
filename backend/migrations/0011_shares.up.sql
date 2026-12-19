-- A share has its own version and credential, separate from invitations.
CREATE TABLE tp_shares PARTITION OF tp_entities FOR VALUES IN ('share');
ALTER TABLE tp_shares
    ADD CONSTRAINT tp_shares_book FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT tp_shares_key CHECK (entity_key = book_id::text),
    ADD CONSTRAINT tp_shares_shared CHECK (private_to IS NULL),
    ADD CONSTRAINT tp_shares_mode CHECK ((data->>'mode' IN ('live', 'final')) IS TRUE),
    ADD CONSTRAINT tp_shares_enabled CHECK ((jsonb_typeof(data->'enabled') = 'boolean') IS TRUE),
    ADD CONSTRAINT tp_shares_credentials CHECK (CASE WHEN data->'enabled' = 'true'::jsonb THEN
        (jsonb_typeof(data->'_digest') = 'string' AND data->>'_digest' ~ '^[0-9a-f]{64}$'
        AND jsonb_typeof(data->'_nonce') = 'string' AND data->>'_nonce' ~ '^[0-9a-f]{64}$') IS TRUE
        ELSE data->>'_digest' IS NULL AND data->>'_nonce' IS NULL END);

CREATE UNIQUE INDEX tp_shares_digest ON tp_shares ((data->>'_digest'))
    WHERE deleted_at IS NULL AND data->'enabled' = 'true'::jsonb;
