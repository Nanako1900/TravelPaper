-- Restoring the previous check also guards soft-deleted candidate photos.
ALTER TABLE tp_attachments
    DROP CONSTRAINT tp_attachments_role,
    ADD CONSTRAINT tp_attachments_role CHECK ((
        (data->>'visibility' = CASE WHEN private_to IS NULL THEN 'book' ELSE 'private' END)
        AND CASE data->>'role'
            WHEN 'inbox' THEN private_to IS NOT NULL AND data->'target' = 'null'::jsonb
            WHEN 'receipt' THEN data#>>'{target,type}' = 'expense'
            WHEN 'voucher' THEN private_to IS NULL AND data#>>'{target,type}' IN ('item','booking')
            WHEN 'photo' THEN private_to IS NULL AND data#>>'{target,type}' IN ('item','day','book')
                AND data->>'mime' <> 'application/pdf' AND jsonb_typeof(data->'photo') = 'object'
            ELSE false
        END
    ) IS TRUE);

-- Do not allow an old binary to replay, restore, or return a candidate it
-- does not understand. These helpers only exist inside the rollback.
LOCK TABLE tp_items, tp_bookings, tp_operations, tp_change_sets, tp_snapshots, tp_idempotency_keys IN SHARE MODE;

CREATE FUNCTION tp_0014_data(doc jsonb) RETURNS boolean
    LANGUAGE sql IMMUTABLE STRICT
    RETURN doc->'candidates' NOT IN ('null'::jsonb, '[]'::jsonb)
        OR doc->>'chosen_candidate_id' IS NOT NULL OR doc->>'decide_by' IS NOT NULL
        OR doc->>'_candidate_id' IS NOT NULL OR doc#>>'{target,type}' = 'candidate';

CREATE FUNCTION tp_0014_fields(fields jsonb) RETURNS boolean
    LANGUAGE sql IMMUTABLE STRICT
    RETURN EXISTS (
        SELECT FROM jsonb_array_elements(nullif(fields, 'null')) f
        WHERE f->>'name' IN ('candidates', 'chosen_candidate_id', 'decide_by', 'target')
          AND (tp_0014_data(jsonb_build_object(f->>'name', f->'before'))
            OR tp_0014_data(jsonb_build_object(f->>'name', f->'after')))
    );

DO $$
BEGIN
    IF EXISTS (
        SELECT FROM tp_items WHERE tp_0014_data(data)
        UNION ALL
        SELECT FROM tp_bookings WHERE tp_0014_data(data)
        UNION ALL
        SELECT FROM tp_operations
            WHERE kind IN ('item','attachment','booking')
              AND (tp_0014_data(before_data->'data') OR tp_0014_data(after_data->'data')
                OR tp_0014_fields(fields))
        UNION ALL
        SELECT FROM tp_change_sets, jsonb_array_elements(pending) op
            WHERE op#>>'{After,kind}' IN ('item','attachment','booking')
              AND (tp_0014_data(op#>'{Before,data}') OR tp_0014_data(op#>'{After,data}')
                OR tp_0014_fields(op->'Fields'))
        UNION ALL
        SELECT FROM tp_snapshots, jsonb_array_elements(records) r
            WHERE r->>'kind' IN ('item','attachment','booking') AND tp_0014_data(r->'data')
    ) OR EXISTS (
        WITH cached AS MATERIALIZED (
            SELECT tp_0013_replay_json(response_body, response_status) AS body, response_status
            FROM tp_idempotency_keys
            WHERE position('candidate'::bytea in response_body) > 0
               OR position('decide_by'::bytea in response_body) > 0
               OR position('\x5c75'::bytea in response_body) > 0 -- Unicode-escaped keys
        ), replies AS (
            SELECT body FROM cached WHERE response_status BETWEEN 200 AND 299
            UNION ALL
            SELECT jsonb_array_elements(CASE WHEN jsonb_typeof(body->'results') = 'array'
                THEN body->'results' END) FROM cached WHERE response_status BETWEEN 200 AND 299
        )
        SELECT FROM cached WHERE response_status = 409 AND tp_0014_data(body#>'{error,details,current}')
        UNION ALL
        SELECT FROM replies WHERE tp_0014_data(body)
        UNION ALL
        SELECT FROM replies, jsonb_array_elements(
            coalesce(nullif(body->'ops', 'null'), '[]') ||
            coalesce(nullif(body#>'{change_set,ops}', 'null'), '[]')) op
            WHERE op->>'entity' IN ('item','attachment','booking')
              AND tp_0014_fields(CASE WHEN jsonb_typeof(op->'fields') = 'array' THEN op->'fields' END)
    ) THEN
        RAISE EXCEPTION 'candidate data requires migration 0014'
            USING ERRCODE = '23514', CONSTRAINT = 'tp_candidates_rollback';
    END IF;
END
$$;

DROP FUNCTION tp_0014_fields(jsonb);
DROP FUNCTION tp_0014_data(jsonb);
