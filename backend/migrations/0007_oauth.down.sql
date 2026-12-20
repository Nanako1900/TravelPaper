-- Refuse to roll back until all issued connections have been revoked.
ALTER TABLE tp_ai_connections ADD CONSTRAINT tp_no_grants CHECK (false);
DROP TABLE tp_oauth_tokens;
DROP TABLE tp_ai_connections;
DROP TABLE tp_oauth_codes;
DROP TABLE tp_oauth_clients;
