-- Missing JSON fields must fail a required check, not pass as SQL NULL.
CREATE FUNCTION tp_ledger_id(v text) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN (v COLLATE "C" ~ '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$') IS TRUE;

CREATE FUNCTION tp_ledger_money(v jsonb) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN CASE WHEN jsonb_typeof(v) = 'object' THEN
        (jsonb_typeof(v->'amount') = 'number'
        AND (v->>'amount') COLLATE "C" ~ '^[1-9][0-9]{0,15}$'
        AND v->'amount' <= '9007199254740991'::jsonb
        AND (v->>'currency') COLLATE "C" ~ '^[A-Z]{3}$'
        AND v - 'amount' - 'currency' = '{}'::jsonb) IS TRUE
        ELSE false END;

CREATE TABLE tp_expenses PARTITION OF tp_entities FOR VALUES IN ('expense');
ALTER TABLE tp_expenses
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT tp_expenses_id CHECK (tp_ledger_id(entity_key)),
    ADD CONSTRAINT tp_expenses_date CHECK ((data->>'date' ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$'
        AND pg_input_is_valid(data->>'date', 'date')) IS TRUE),
    ADD CONSTRAINT tp_expenses_category CHECK ((data->>'category' IN ('transport','stay','food','sight','shop','other')) IS TRUE),
    ADD CONSTRAINT tp_expenses_amount CHECK (tp_ledger_money(data->'amount')),
    ADD CONSTRAINT tp_expenses_charged CHECK (data->>'charged' IS NULL OR tp_ledger_money(data->'charged')),
    ADD CONSTRAINT tp_expenses_payers CHECK (CASE WHEN jsonb_typeof(data->'payers') = 'array'
        THEN jsonb_array_length(data->'payers') BETWEEN 1 AND 2
            AND (data#>>'{split,mode}' <> 'personal' OR jsonb_array_length(data->'payers') = 1)
        ELSE false END),
    ADD CONSTRAINT tp_expenses_split CHECK ((data#>>'{split,mode}' IN ('equal','subset','shares','exact','personal')
        AND CASE WHEN jsonb_typeof(data#>'{split,parts}') = 'array'
            THEN jsonb_array_length(data#>'{split,parts}') <= 12 ELSE false END) IS TRUE),
    ADD CONSTRAINT tp_expenses_privacy CHECK ((data#>>'{split,mode}' = 'personal') = (private_to IS NOT NULL)),
    ADD CONSTRAINT tp_expenses_item CHECK (data->>'item_id' IS NULL OR tp_ledger_id(data->>'item_id')),
    ADD CONSTRAINT tp_expenses_booking CHECK (data->>'booking_id' IS NULL
        OR (private_to IS NULL AND tp_ledger_id(data->>'booking_id')));
CREATE UNIQUE INDEX tp_expenses_live_booking ON tp_expenses (book_id, (data->>'booking_id'))
    WHERE deleted_at IS NULL AND private_to IS NULL AND data->>'booking_id' IS NOT NULL;

-- Currency addresses the live rate; the immutable entity key identifies its history.
CREATE TABLE tp_rates PARTITION OF tp_entities FOR VALUES IN ('rate');
ALTER TABLE tp_rates
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT tp_rates_id CHECK (tp_ledger_id(entity_key)),
    ADD CONSTRAINT tp_rates_shared CHECK (private_to IS NULL),
    ADD CONSTRAINT tp_rates_fields CHECK (data - 'currency' - 'rate' - '_settle_currency' = '{}'::jsonb),
    ADD CONSTRAINT tp_rates_destination CHECK (((data->>'_settle_currency') COLLATE "C" ~ '^[A-Z]{3}$'
        AND data->>'_settle_currency' IS DISTINCT FROM data->>'currency') IS TRUE),
    ADD CONSTRAINT tp_rates_currency CHECK (((data->>'currency') COLLATE "C" ~ '^[A-Z]{3}$') IS TRUE),
    ADD CONSTRAINT tp_rates_value CHECK ((jsonb_typeof(data->'rate') = 'string'
        AND (data->>'rate') COLLATE "C" ~ '^(0|[1-9][0-9]{0,11})([.][0-9]{1,12})?$'
        AND data->>'rate' !~ '^0([.]0+)?$') IS TRUE);
CREATE UNIQUE INDEX tp_rates_currency_key ON tp_rates (book_id, (data->>'currency'));

-- Suggestions are calculated, never persisted.
CREATE TABLE tp_transfers PARTITION OF tp_entities FOR VALUES IN ('transfer');
ALTER TABLE tp_transfers
    ADD FOREIGN KEY (book_id) REFERENCES tp_books (book_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT tp_transfers_id CHECK (tp_ledger_id(entity_key)),
    ADD CONSTRAINT tp_transfers_shared CHECK (private_to IS NULL),
    ADD CONSTRAINT tp_transfers_fields CHECK (data - 'from_member_id' - 'to_member_id' - 'amount' - 'status' = '{}'::jsonb),
    ADD CONSTRAINT tp_transfers_members CHECK (tp_ledger_id(data->>'from_member_id')
        AND tp_ledger_id(data->>'to_member_id') AND data->>'from_member_id' <> data->>'to_member_id'),
    ADD CONSTRAINT tp_transfers_amount CHECK (tp_ledger_money(data->'amount')),
    ADD CONSTRAINT tp_transfers_status CHECK ((data->>'status' IN ('sent','confirmed')) IS TRUE);
