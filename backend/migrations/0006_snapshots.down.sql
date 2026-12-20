-- As with ledger rollback, keep the DDL locks while checking for rows
-- that would be lost or made unreadable by the previous application.
ALTER TABLE tp_entities ADD CONSTRAINT tp_history_rollback_entities
    CHECK (kind NOT IN ('page', 'journal'));
ALTER TABLE tp_operations ADD CONSTRAINT tp_history_rollback_operations
    CHECK (kind NOT IN ('page', 'journal', 'snapshot'));
ALTER TABLE tp_change_sets ADD CONSTRAINT tp_history_rollback_pending
    CHECK (NOT (pending @? '$[*].After.kind ? (@ == "page" || @ == "journal" || @ == "snapshot")'));
ALTER TABLE tp_snapshots ADD CONSTRAINT tp_history_rollback_snapshots CHECK (false);
ALTER TABLE tp_change_sets ADD CONSTRAINT tp_history_rollback_closed CHECK (NOT closed);

DROP INDEX tp_operations_private;
DROP TABLE tp_snapshots;
DROP FUNCTION tp_snapshot_immutable();
DROP FUNCTION tp_snapshot_book(jsonb, uuid);
ALTER TABLE tp_members DROP CONSTRAINT tp_members_book_key;
ALTER TABLE tp_change_sets DROP CONSTRAINT tp_change_sets_book_id;
ALTER TABLE tp_change_sets DROP CONSTRAINT tp_history_rollback_pending;
ALTER TABLE tp_operations DROP CONSTRAINT tp_history_rollback_operations;
ALTER TABLE tp_entities DROP CONSTRAINT tp_history_rollback_entities;

ALTER TABLE tp_entities DETACH PARTITION tp_journals;
ALTER TABLE tp_entities DETACH PARTITION tp_pages;
DROP TABLE tp_journals;
DROP TABLE tp_pages;
ALTER TABLE tp_change_sets DROP COLUMN closed;
