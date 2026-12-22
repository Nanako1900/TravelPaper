-- Dropping a live audience would reveal private activity after rollback.
ALTER TABLE tp_daily_owners ADD CONSTRAINT tp_daily_rollback_empty CHECK (false);
DROP TABLE tp_daily_owners;
