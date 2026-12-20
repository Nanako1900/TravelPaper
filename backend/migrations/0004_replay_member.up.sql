-- Even a no-op POST without a change set belongs to its original member.
-- Older entries are resolved from their original group when read.
ALTER TABLE tp_idempotency_keys ADD COLUMN member_id uuid;
