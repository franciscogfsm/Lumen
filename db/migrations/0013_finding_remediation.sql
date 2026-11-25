-- Keep review history with the finding so it travels through task archives.
-- Nullable for previously created archives, which have no history field.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS remediation_history JSONB;
