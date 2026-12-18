-- Runtime mode, limits, volumes, env, secrets, audit, configure and volume_delete jobs.
-- Semicolons appear only at the end of statements.

ALTER TABLE applications ADD COLUMN runtime TEXT NOT NULL DEFAULT 'dockerfile';

ALTER TABLE applications ADD CONSTRAINT applications_runtime_check CHECK (runtime IN ('dockerfile', 'compose'));

ALTER TABLE applications ADD COLUMN compose_path TEXT NOT NULL DEFAULT '';

ALTER TABLE applications ADD COLUMN published_service TEXT NOT NULL DEFAULT '';

ALTER TABLE applications ADD COLUMN cpu_limit TEXT NOT NULL DEFAULT '';

ALTER TABLE applications ADD COLUMN memory_limit_mib INTEGER;

ALTER TABLE deployments ADD COLUMN image_refs JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE application_volumes (
    id TEXT PRIMARY KEY,
    application_id TEXT REFERENCES applications (id) ON DELETE SET NULL,
    environment_id TEXT NOT NULL REFERENCES docker_environments (id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    mount_path TEXT NOT NULL,
    service TEXT NOT NULL DEFAULT '',
    docker_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX application_volumes_app_name ON application_volumes (application_id, name) WHERE application_id IS NOT NULL;

CREATE UNIQUE INDEX application_volumes_app_path ON application_volumes (application_id, mount_path) WHERE application_id IS NOT NULL;

CREATE INDEX application_volumes_environment_id ON application_volumes (environment_id);

CREATE TABLE application_env (
    application_id TEXT NOT NULL REFERENCES applications (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (application_id, name)
);

CREATE TABLE application_secrets (
    application_id TEXT NOT NULL REFERENCES applications (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    ciphertext TEXT NOT NULL,
    PRIMARY KEY (application_id, name)
);

CREATE TABLE application_config_pending (
    application_id TEXT PRIMARY KEY REFERENCES applications (id) ON DELETE CASCADE,
    job_id TEXT NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    payload JSONB NOT NULL
);

CREATE TABLE audit_logs (
    id TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    action TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id TEXT NOT NULL DEFAULT '',
    target_name TEXT NOT NULL DEFAULT '',
    result TEXT NOT NULL
);

CREATE INDEX audit_logs_created_at ON audit_logs (created_at DESC);

ALTER TABLE jobs ALTER COLUMN application_id DROP NOT NULL;

ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;

ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'rollback', 'stop', 'delete', 'publish', 'configure', 'volume_delete'));
