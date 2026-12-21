-- 唯一可靠的回路是部署前的备份。回退无法还原原始署名、许可和分享授权。
-- For compatibility with the previous release, use the source name
-- as author and an explicit no-permission notice for external/AI licenses.
-- Own licenses can be null. Keep external photo sharing disabled.
UPDATE tp_legs SET data = tp_0013_data('leg', data, true)
    WHERE data ? 'line' OR data->>'mode' IN
        ('metro','train','high_speed_rail','tram','car','ferry','flight','bike');
UPDATE tp_attachments SET data = tp_0013_data('attachment', data, true)
    WHERE data->>'role' = 'photo' AND data->'photo' ? 'source_url';
UPDATE tp_shares SET data = tp_0013_data('share', data, true)
    WHERE jsonb_typeof(data->'include') = 'object'
      AND data#>'{include,external_photos}' IS DISTINCT FROM 'false'::jsonb;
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

-- Replays outlive their entities. Preserve all bytes for unrelated bodies.
WITH old AS MATERIALIZED (
    SELECT actor_scope, key_hash, tp_0013_replay_json(response_body, response_status) AS value
    FROM tp_idempotency_keys
    WHERE position('"photo"'::bytea in response_body) > 0
       OR position('"mode"'::bytea in response_body) > 0
       OR position('"line"'::bytea in response_body) > 0
       OR position('"include"'::bytea in response_body) > 0
       OR position('\x5c75'::bytea in response_body) > 0 -- Unicode-escaped keys
), changed AS MATERIALIZED (
    SELECT *, tp_0013_rewrite(value, 'reply', true) AS replacement FROM old
)
UPDATE tp_idempotency_keys AS k SET response_body = convert_to(c.replacement::text, 'UTF8')
    FROM changed c WHERE k.actor_scope = c.actor_scope AND k.key_hash = c.key_hash
        AND c.replacement IS DISTINCT FROM c.value;

DROP FUNCTION tp_0013_replay_json(bytea, smallint);
DROP FUNCTION tp_0013_rewrite(jsonb, text, boolean);
DROP FUNCTION tp_0013_data(text, jsonb, boolean);
DROP FUNCTION tp_0013_include(jsonb, boolean);
DROP FUNCTION tp_0013_photo(jsonb, boolean);
DROP FUNCTION tp_0013_mode(jsonb, boolean);
