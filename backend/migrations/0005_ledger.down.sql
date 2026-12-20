-- Validate while holding the DDL locks. Refuse to strand a ledger row,
-- its retained operation history or a proposal that was never applied.
ALTER TABLE tp_entities ADD CONSTRAINT tp_ledger_rollback_entities
    CHECK (kind NOT IN ('expense', 'rate', 'transfer'));
ALTER TABLE tp_operations ADD CONSTRAINT tp_ledger_rollback_operations
    CHECK (kind NOT IN ('expense', 'rate', 'transfer'));
-- pending stores state.Operation.After with core.Record's JSON keys.
ALTER TABLE tp_change_sets ADD CONSTRAINT tp_ledger_rollback_pending
    CHECK (NOT (pending @? '$[*].After.kind ? (@ == "expense" || @ == "rate" || @ == "transfer")'));

ALTER TABLE tp_change_sets DROP CONSTRAINT tp_ledger_rollback_pending;
ALTER TABLE tp_operations DROP CONSTRAINT tp_ledger_rollback_operations;
ALTER TABLE tp_entities DROP CONSTRAINT tp_ledger_rollback_entities;

-- tp_trash has a foreign key to the parent. Detach the empty partitions
-- first so the foreign key still protects the remaining entities.
ALTER TABLE tp_entities DETACH PARTITION tp_transfers;
ALTER TABLE tp_entities DETACH PARTITION tp_rates;
ALTER TABLE tp_entities DETACH PARTITION tp_expenses;
DROP TABLE tp_transfers;
DROP TABLE tp_rates;
DROP TABLE tp_expenses;
DROP FUNCTION tp_ledger_money(jsonb);
DROP FUNCTION tp_ledger_id(text);
