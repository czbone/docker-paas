-- One deployment target per application, health, and rollback.
-- Semicolons appear only at the end of statements.

ALTER TABLE applications DROP CONSTRAINT applications_host_port_key;

ALTER TABLE applications ADD CONSTRAINT applications_environment_host_port_key UNIQUE (environment_id, host_port);

ALTER TABLE applications ADD COLUMN health_status TEXT NOT NULL DEFAULT 'none';

ALTER TABLE applications ADD CONSTRAINT applications_health_status_check CHECK (health_status IN ('none', 'starting', 'healthy', 'unhealthy'));

ALTER TABLE deployments ADD COLUMN action TEXT NOT NULL DEFAULT 'deploy';

ALTER TABLE deployments ADD CONSTRAINT deployments_action_check CHECK (action IN ('deploy', 'rollback'));

ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;

ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'rollback', 'stop'));

CREATE TABLE deployment_targets (
    id TEXT PRIMARY KEY,
    application_id TEXT NOT NULL UNIQUE REFERENCES applications (id) ON DELETE CASCADE,
    environment_id TEXT NOT NULL REFERENCES docker_environments (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO deployment_targets (id, application_id, environment_id)
SELECT gen_random_uuid()::text, id, environment_id FROM applications;
