-- Refuse to leave files on disk or history that the old service cannot read.
ALTER TABLE tp_entities ADD CONSTRAINT tp_files_rollback_entities CHECK (kind <> 'attachment');
ALTER TABLE tp_operations ADD CONSTRAINT tp_files_rollback_ops CHECK (kind <> 'attachment');
ALTER TABLE tp_change_sets ADD CONSTRAINT tp_files_rollback_pending
    CHECK (NOT (pending @? '$[*].After.kind ? (@ == "attachment")'));
ALTER TABLE tp_file_objects ADD CONSTRAINT tp_files_rollback_objects CHECK (false);

ALTER TABLE tp_entities DETACH PARTITION tp_attachments;
DROP TABLE tp_attachments;
DROP TABLE tp_file_objects;
ALTER TABLE tp_change_sets DROP CONSTRAINT tp_files_rollback_pending;
ALTER TABLE tp_operations DROP CONSTRAINT tp_files_rollback_ops;
ALTER TABLE tp_entities DROP CONSTRAINT tp_files_rollback_entities;
