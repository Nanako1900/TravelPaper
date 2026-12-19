-- Do not silently drop link settings or leave operations the old binary
-- could replay. The guards and detach run inside the migration transaction.
ALTER TABLE tp_entities ADD CONSTRAINT tp_shares_rollback_entities CHECK (kind <> 'share');
ALTER TABLE tp_operations ADD CONSTRAINT tp_shares_rollback_ops CHECK (kind <> 'share');
ALTER TABLE tp_entities DETACH PARTITION tp_shares;
DROP TABLE tp_shares;
ALTER TABLE tp_operations DROP CONSTRAINT tp_shares_rollback_ops;
ALTER TABLE tp_entities DROP CONSTRAINT tp_shares_rollback_entities;
