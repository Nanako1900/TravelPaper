-- These value converters are used by the matching down migration too.
-- Do not recursively search all JSON keys. A page, an expense split and
-- a transport detail may contain unrelated values with the same names.
CREATE FUNCTION tp_0014_mode(value jsonb, legacy boolean) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE STRICT AS $$
BEGIN
    IF legacy THEN
        CASE value
            WHEN '"metro"' THEN RETURN '"subway"';
            WHEN '"train"' THEN RETURN '"jr"';
            WHEN '"high_speed_rail"' THEN RETURN '"shinkansen"';
            WHEN '"tram"', '"car"', '"ferry"', '"flight"', '"bike"' THEN
                RAISE EXCEPTION 'leg mode has no legacy equivalent'
                    USING ERRCODE = '23514', CONSTRAINT = 'tp_legs_rollback_mode';
            ELSE RETURN value;
        END CASE;
    END IF;
    RETURN CASE value
        WHEN '"subway"' THEN '"metro"'::jsonb
        WHEN '"jr"' THEN '"train"'::jsonb
        WHEN '"shinkansen"' THEN '"high_speed_rail"'::jsonb
        ELSE value END;
END
$$;

CREATE FUNCTION tp_0014_photo(value jsonb, legacy boolean) RETURNS jsonb
LANGUAGE sql IMMUTABLE STRICT
RETURN CASE WHEN jsonb_typeof(value) <> 'object' THEN value
            -- Album cover fields have no sibling _source_only marker in
            -- deltas. This exact two-key credit must stay compact on disk.
            WHEN value->>'origin' = 'own' AND value ? 'source_name'
                AND value - 'origin' - 'source_name' = '{}'::jsonb THEN value
            WHEN legacy AND value->>'source_name' IS NULL THEN value
            WHEN legacy THEN value || jsonb_build_object(
                'author', value->'source_name',
                'license', CASE WHEN value->>'origin' <> 'own'
                    THEN 'Unknown license. No permission granted.' END)
            ELSE value - 'author' - 'license' END;

-- A rollback can restore the old shape, never lost attribution or consent.
CREATE FUNCTION tp_0014_include(value jsonb, legacy boolean) RETURNS jsonb
LANGUAGE sql IMMUTABLE STRICT
RETURN CASE WHEN jsonb_typeof(value) <> 'object' THEN value
            WHEN legacy THEN value || '{"external_photos":false}'::jsonb
            ELSE value - 'external_photos' END;

CREATE FUNCTION tp_0014_data(kind text, value jsonb, legacy boolean) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE STRICT AS $$
BEGIN
    IF kind = 'attachment' AND value->>'role' = 'photo' AND value ? 'photo' THEN
        RETURN jsonb_set(value, '{photo}', tp_0014_photo(value->'photo', legacy));
    END IF;
    IF kind = 'share' AND value ? 'include' THEN
        RETURN jsonb_set(value, '{include}', tp_0014_include(value->'include', legacy));
    END IF;
    IF kind = 'leg' AND value ? 'mode' THEN
        value := jsonb_set(value, '{mode}', tp_0014_mode(value->'mode', legacy));
        IF legacy AND value->>'line' IS NOT NULL THEN
            RAISE EXCEPTION 'leg line cannot be represented by legacy legs'
                USING ERRCODE = '23514', CONSTRAINT = 'tp_legs_rollback_line';
        END IF;
        IF legacy THEN
            RETURN value - 'line';
        END IF;
    END IF;
    RETURN value;
END
$$;

-- Arrays of operations and fields must stay ordered. Held operations
-- use state.Operation's capitalized JSON keys; published operations
-- store the fields separately, and return lowercase keys over HTTP.
CREATE FUNCTION tp_0014_rewrite(doc jsonb, shape text, legacy boolean) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE STRICT AS $$
DECLARE
    k text;
    edge text;
BEGIN
    IF jsonb_typeof(doc) = 'array' THEN
        RETURN (SELECT coalesce(jsonb_agg(tp_0014_rewrite(x, shape, legacy) ORDER BY n), '[]')
                FROM jsonb_array_elements(doc) WITH ORDINALITY AS a(x,n));
    END IF;
    IF jsonb_typeof(doc) <> 'object' THEN
        RETURN doc;
    END IF;
    CASE shape
        WHEN 'record' THEN
            k := doc->>'kind';
            IF k IN ('leg','attachment','share') AND doc ? 'data' THEN
                doc := jsonb_set(doc, '{data}', tp_0014_data(k, doc->'data', legacy));
            END IF;
        WHEN 'pending' THEN
            k := doc#>>'{After,kind}';
            IF k IN ('leg','attachment','share') THEN
                FOREACH edge IN ARRAY ARRAY['Before','After','Fields'] LOOP
                    IF doc ? edge THEN
                        doc := jsonb_set(doc, ARRAY[edge], tp_0014_rewrite(doc->edge,
                            CASE WHEN edge = 'Fields' THEN k ELSE 'record' END, legacy));
                    END IF;
                END LOOP;
            END IF;
        WHEN 'attachment', 'leg', 'share' THEN
            IF shape = 'leg' AND legacy AND doc->>'name' = 'line'
               AND (doc->>'before' IS NOT NULL OR doc->>'after' IS NOT NULL) THEN
                RAISE EXCEPTION 'leg history contains a line'
                    USING ERRCODE = '23514', CONSTRAINT = 'tp_legs_rollback_line';
            END IF;
            FOREACH edge IN ARRAY ARRAY['before','after'] LOOP
                IF doc ? edge AND shape = 'attachment' AND doc->>'name' = 'photo' THEN
                    doc := jsonb_set(doc, ARRAY[edge], tp_0014_photo(doc->edge, legacy));
                ELSIF doc ? edge AND shape = 'share' AND doc->>'name' = 'include' THEN
                    doc := jsonb_set(doc, ARRAY[edge], tp_0014_include(doc->edge, legacy));
                ELSIF doc ? edge AND shape = 'leg' AND doc->>'name' = 'mode' THEN
                    doc := jsonb_set(doc, ARRAY[edge], tp_0014_mode(doc->edge, legacy));
                END IF;
            END LOOP;
        WHEN 'operation' THEN
            k := doc->>'entity';
            IF k IN ('leg','attachment','share') AND doc ? 'fields' THEN
                doc := jsonb_set(doc, '{fields}', tp_0014_rewrite(doc->'fields', k, legacy));
            END IF;
        WHEN 'reply', 'current' THEN
            -- Only a conflict's current entity is a projection. Do not
            -- interpret arbitrary error details as operations or results.
            IF shape = 'reply' AND doc#>>'{error,code}' = 'version_conflict'
                AND jsonb_typeof(doc#>'{error,details,current}') = 'object' THEN
                RETURN jsonb_set(doc, '{error,details,current}',
                    tp_0014_rewrite(doc#>'{error,details,current}', 'current', legacy));
            END IF;
            IF doc->>'role' = 'photo' AND doc#>>'{photo,origin}' IN ('own','external','ai_generated') THEN
                RETURN tp_0014_data('attachment', doc, legacy);
            ELSIF doc->>'mode' IN ('live','final') AND jsonb_typeof(doc->'enabled') = 'boolean'
                AND jsonb_typeof(doc->'include') = 'object' THEN
                RETURN tp_0014_data('share', doc, legacy);
            ELSIF doc ?& ARRAY['mode','date','from_item_id','to_item_id'] THEN
                RETURN tp_0014_data('leg', doc, legacy);
            END IF;
            IF shape = 'current' THEN
                RETURN doc;
            END IF;
            FOREACH edge IN ARRAY ARRAY['ops','change_set','results'] LOOP
                IF doc ? edge THEN
                    doc := jsonb_set(doc, ARRAY[edge], tp_0014_rewrite(doc->edge,
                        CASE WHEN edge = 'ops' THEN 'operation' ELSE 'reply' END, legacy));
                END IF;
            END LOOP;
    END CASE;
    RETURN doc;
END
$$;

-- The writer marshals successful outcomes, but the table allows arbitrary
-- bytea. A byte match is only a prefilter. Keep the exception handler at
-- the conversion boundary so a real rollback constraint is never swallowed.
CREATE FUNCTION tp_0014_replay_json(body bytea, status smallint) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE STRICT AS $$
DECLARE
    doc jsonb;
BEGIN
    IF status NOT BETWEEN 200 AND 299 AND status <> 409 THEN
        RETURN NULL;
    END IF;
    doc := convert_from(body, 'UTF8')::jsonb;
    IF status = 409 AND (doc#>>'{error,code}' IS DISTINCT FROM 'version_conflict'
        OR jsonb_typeof(doc#>'{error,details,current}') IS DISTINCT FROM 'object') THEN
        RETURN NULL;
    END IF;
    RETURN doc;
EXCEPTION WHEN data_exception OR statement_too_complex THEN
    RETURN NULL;
END
$$;

-- Both row images and the field deltas are replayed by the engine.
UPDATE tp_legs SET data = tp_0014_data('leg', data, false)
    WHERE data->>'mode' IN ('subway','jr','shinkansen');
UPDATE tp_attachments SET data = tp_0014_data('attachment', data, false)
    WHERE data->>'role' = 'photo' AND data->'photo' ?| ARRAY['author','license'];
UPDATE tp_shares SET data = tp_0014_data('share', data, false)
    WHERE data->'include' ? 'external_photos';
UPDATE tp_operations SET before_data = tp_0014_rewrite(before_data, 'record', false),
    after_data = tp_0014_rewrite(after_data, 'record', false),
    fields = tp_0014_rewrite(fields, kind, false)
    WHERE kind IN ('leg','attachment','share');
UPDATE tp_change_sets SET pending = tp_0014_rewrite(pending, 'pending', false)
    WHERE pending @? '$[*].After.kind ? (@ == "leg" || @ == "attachment" || @ == "share")';

-- The named trigger and the schema changes share the migration transaction.
ALTER TABLE tp_snapshots DISABLE TRIGGER tp_snapshots_immutable;
UPDATE tp_snapshots SET records = tp_0014_rewrite(records, 'record', false)
    WHERE records @? '$[*].kind ? (@ == "leg" || @ == "attachment" || @ == "share")';
ALTER TABLE tp_snapshots ENABLE TRIGGER tp_snapshots_immutable;

-- Replays outlive their entities. Preserve all bytes for unrelated bodies.
WITH old AS MATERIALIZED (
    SELECT actor_scope, key_hash, tp_0014_replay_json(response_body, response_status) AS value
    FROM tp_idempotency_keys
    WHERE position('"photo"'::bytea in response_body) > 0
       OR position('"mode"'::bytea in response_body) > 0
       OR position('"line"'::bytea in response_body) > 0
       OR position('"include"'::bytea in response_body) > 0
       OR position('\x5c75'::bytea in response_body) > 0 -- Unicode-escaped keys
), changed AS MATERIALIZED (
    SELECT *, tp_0014_rewrite(value, 'reply', false) AS replacement FROM old
)
UPDATE tp_idempotency_keys AS k SET response_body = convert_to(c.replacement::text, 'UTF8')
    FROM changed c WHERE k.actor_scope = c.actor_scope AND k.key_hash = c.key_hash
        AND c.replacement IS DISTINCT FROM c.value;
