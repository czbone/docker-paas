-- Environment scope: per-agent token hash, and application/job ownership.
-- Semicolons appear only at the end of statements.

ALTER TABLE agents ADD COLUMN token_hash TEXT;

CREATE UNIQUE INDEX agents_token_hash_key ON agents (token_hash);

CREATE UNIQUE INDEX agents_environment_id_key ON agents (environment_id);

ALTER TABLE applications ADD COLUMN environment_id TEXT;

UPDATE applications
SET environment_id = (SELECT id FROM docker_environments WHERE name = 'local')
WHERE environment_id IS NULL;

ALTER TABLE applications ALTER COLUMN environment_id SET NOT NULL;

ALTER TABLE applications
    ADD CONSTRAINT applications_environment_id_fkey
    FOREIGN KEY (environment_id) REFERENCES docker_environments (id) ON DELETE RESTRICT;

ALTER TABLE jobs ADD COLUMN environment_id TEXT;

UPDATE jobs AS j
SET environment_id = a.environment_id
FROM applications AS a
WHERE a.id = j.application_id AND j.environment_id IS NULL;

ALTER TABLE jobs ALTER COLUMN environment_id SET NOT NULL;

ALTER TABLE jobs
    ADD CONSTRAINT jobs_environment_id_fkey
    FOREIGN KEY (environment_id) REFERENCES docker_environments (id) ON DELETE RESTRICT;

CREATE INDEX jobs_environment_status_created ON jobs (environment_id, status, created_at);
