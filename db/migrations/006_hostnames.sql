-- SSL hostnames and the publish job.
-- Semicolons appear only at the end of statements.

CREATE TABLE application_hostnames (
    hostname TEXT PRIMARY KEY,
    application_id TEXT NOT NULL REFERENCES applications (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX application_hostnames_application_id ON application_hostnames (application_id);

CREATE TABLE admin_hostnames (
    hostname TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;

ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'rollback', 'stop', 'delete', 'publish'));
