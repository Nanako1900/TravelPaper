-- Both row images and the field deltas are replayed by the engine.
UPDATE tp_legs SET data = tp_0013_data('leg', data, true);
UPDATE tp_attachments SET data = tp_0013_data('attachment', data, true)
    WHERE data->>'role' = 'photo';
UPDATE tp_shares SET data = tp_0013_data('share', data, true);
UPDATE tp_operations SET before_data = tp_0013_rewrite(before_data, 'record', true),
    after_data = tp_0013_rewrite(after_data, 'record', true),
    fields = tp_0013_rewrite(fields, kind, true)
    WHERE kind IN ('leg','attachment','share');
UPDATE tp_change_sets SET pending = tp_0013_rewrite(pending, 'pending', true)
    WHERE pending @? '$[*].After.kind ? (@ == "leg" || @ == "attachment" || @ == "share")';

-- The named trigger and the schema changes share the migration transaction.
ALTER TABLE tp_snapshots DISABLE TRIGGER tp_snapshots_immutable;
UPDATE tp_snapshots SET records = tp_0013_rewrite(records, 'record', true)
    WHERE records @? '$[*].kind ? (@ == "leg" || @ == "attachment" || @ == "share")';
ALTER TABLE tp_snapshots ENABLE TRIGGER tp_snapshots_immutable;

-- Successful POSTs store the serialized reply even if the entity has
-- since disappeared. Keep unrelated replies byte-for-byte unchanged.
WITH old AS MATERIALIZED (
    SELECT actor_scope, key_hash, convert_from(response_body, 'UTF8')::jsonb AS value
    FROM tp_idempotency_keys
    WHERE position('"photo"'::bytea in response_body) > 0
       OR position('"mode"'::bytea in response_body) > 0
       OR position('"line"'::bytea in response_body) > 0
       OR position('"include"'::bytea in response_body) > 0
), changed AS MATERIALIZED (
    SELECT *, tp_0013_rewrite(value, 'reply', true) AS replacement FROM old
)
UPDATE tp_idempotency_keys AS k SET response_body = convert_to(c.replacement::text, 'UTF8')
    FROM changed c WHERE k.actor_scope = c.actor_scope AND k.key_hash = c.key_hash
        AND c.replacement IS DISTINCT FROM c.value;

DROP FUNCTION tp_0013_rewrite(jsonb, text, boolean);
DROP FUNCTION tp_0013_data(text, jsonb, boolean);
DROP FUNCTION tp_0013_include(jsonb, boolean);
DROP FUNCTION tp_0013_photo(jsonb, boolean);
DROP FUNCTION tp_0013_mode(jsonb, boolean);
