-- Find just the edit responsible for a live expense, even when an older
-- change set has been appended to. Do not index JSON bodies.
CREATE INDEX tp_expense_edits ON tp_operations (entity_key, after_version, change_set_id)
    WHERE kind='expense' AND action='update';
