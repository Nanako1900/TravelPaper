-- Identify the uploading account via immutable group metadata. No photo,
-- attachment, operation body or snapshot is rewritten.
CREATE INDEX tp_attachment_creators ON tp_operations (entity_key, change_set_id)
    WHERE kind='attachment' AND before_version=0;
CREATE INDEX tp_held_uploads ON tp_change_sets (id) WHERE status='held';
