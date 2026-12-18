-- Persist validated Compose service environment and dependencies for recreate jobs.
-- Semicolons appear only at the end of statements.

ALTER TABLE deployments ADD COLUMN compose_runtime JSONB NOT NULL DEFAULT '{}'::jsonb;
