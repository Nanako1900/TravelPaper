-- Keep the optional audience separate from creator attribution. The parent
-- rows are immutable. No existing snapshot body or journal entry is rewritten.
CREATE TABLE tp_daily_owners (
    snapshot_id uuid PRIMARY KEY REFERENCES tp_snapshots (id) ON DELETE CASCADE,
    user_id uuid NOT NULL
);
