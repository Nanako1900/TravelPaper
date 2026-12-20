-- Never restore a cleared permission or roll a connection version back.
ALTER TABLE tp_oauth_codes DROP CONSTRAINT tp_oauth_codes_create_access;
ALTER TABLE tp_ai_connections DROP CONSTRAINT tp_ai_connections_create_access;
DROP INDEX tp_oauth_codes_client;
DROP INDEX tp_ai_connections_client;
DROP INDEX tp_ai_connections_source_code;
ALTER TABLE tp_ai_connections
    DROP CONSTRAINT tp_ai_connections_redemption,
    DROP COLUMN source_code_hash,
    DROP COLUMN source_challenge,
    DROP COLUMN source_redirect_hash;
