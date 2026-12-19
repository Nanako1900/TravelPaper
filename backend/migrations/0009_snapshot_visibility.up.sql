-- The most recent non-reversed delete hides a named save without changing
-- its stored contents. The index is also used by ordinary book reads.
CREATE INDEX tp_snapshot_removals ON tp_operations (entity_key, change_set_id, id)
    WHERE kind = 'snapshot' AND action = 'delete';
