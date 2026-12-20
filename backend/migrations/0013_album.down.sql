-- A downgrade must never strand original files or discard their cleanup queue.
-- Validation takes the table locks before the drops in this transaction.
ALTER TABLE album_photos ADD CONSTRAINT album_rollback_photos CHECK (false);
ALTER TABLE album_cleanup ADD CONSTRAINT album_rollback_cleanup CHECK (false);
ALTER TABLE album_activity ADD CONSTRAINT album_rollback_activity CHECK (false);

DROP TABLE album_leases;
DROP TABLE album_downloads;
DROP TABLE album_activity;
DROP TABLE album_photos;
DROP FUNCTION album_enqueue_cleanup();
DROP FUNCTION album_reserve();
DROP TABLE album_usage;
DROP TABLE album_cleanup;
