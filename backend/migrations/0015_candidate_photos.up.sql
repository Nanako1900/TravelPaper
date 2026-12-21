ALTER TABLE tp_attachments
    DROP CONSTRAINT tp_attachments_role,
    ADD CONSTRAINT tp_attachments_role CHECK ((
        (data->>'visibility' = CASE WHEN private_to IS NULL THEN 'book' ELSE 'private' END)
        AND CASE data->>'role'
            WHEN 'inbox' THEN private_to IS NOT NULL AND data->'target' = 'null'::jsonb
            WHEN 'receipt' THEN data#>>'{target,type}' = 'expense'
            WHEN 'voucher' THEN private_to IS NULL AND data#>>'{target,type}' IN ('item','booking')
            WHEN 'photo' THEN private_to IS NULL AND (
                    data#>>'{target,type}' IN ('item','day','book')
                    OR (data#>>'{target,type}' = 'candidate' AND tp_ledger_id(data#>>'{target,id}'))
                )
                AND data->>'mime' <> 'application/pdf' AND jsonb_typeof(data->'photo') = 'object'
            ELSE false
        END
    ) IS TRUE);
