-- Backup destination, application backup settings, snapshots, restore, protection, backup and restore jobs.
-- Semicolons appear only at the end of statements.

CREATE TABLE backup_destination (
    id TEXT PRIMARY KEY,
    endpoint TEXT NOT NULL,
    bucket TEXT NOT NULL,
    prefix TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT 'us-east-1',
    access_key_ciphertext TEXT NOT NULL,
    secret_key_ciphertext TEXT NOT NULL,
    restic_password_ciphertext TEXT NOT NULL,
    verified_at TIMESTAMPTZ NOT NULL,
    last_scheduled_on DATE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE backup_destination_pending (
    id TEXT PRIMARY KEY,
    endpoint TEXT NOT NULL,
    bucket TEXT NOT NULL,
    prefix TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT 'us-east-1',
    access_key_ciphertext TEXT NOT NULL,
    secret_key_ciphertext TEXT NOT NULL,
    restic_password_ciphertext TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE application_backup_settings (
    application_id TEXT PRIMARY KEY REFERENCES applications (id) ON DELETE CASCADE,
    directories JSONB NOT NULL DEFAULT '[]'::jsonb,
    directory_mode TEXT NOT NULL DEFAULT 'hot',
    database_enabled BOOLEAN NOT NULL DEFAULT false,
    database_service TEXT NOT NULL DEFAULT '',
    database_kind TEXT NOT NULL DEFAULT '',
    database_mode TEXT NOT NULL DEFAULT 'hot',
    database_data_path TEXT NOT NULL DEFAULT '',
    custom_executable TEXT NOT NULL DEFAULT '',
    custom_args JSONB NOT NULL DEFAULT '[]'::jsonb,
    custom_output TEXT NOT NULL DEFAULT '',
    custom_timeout_sec INTEGER,
    stop_scope TEXT NOT NULL DEFAULT 'application',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE application_backup_settings ADD CONSTRAINT application_backup_directory_mode_check CHECK (directory_mode IN ('hot', 'cold'));

ALTER TABLE application_backup_settings ADD CONSTRAINT application_backup_database_mode_check CHECK (database_mode IN ('hot', 'cold'));

ALTER TABLE application_backup_settings ADD CONSTRAINT application_backup_stop_scope_check CHECK (stop_scope IN ('application', 'service'));

CREATE TABLE backup_snapshots (
    id TEXT PRIMARY KEY,
    job_id TEXT REFERENCES jobs (id) ON DELETE SET NULL,
    kind TEXT NOT NULL,
    application_id TEXT,
    application_name TEXT NOT NULL DEFAULT '',
    environment_id TEXT,
    mode TEXT NOT NULL,
    destination TEXT NOT NULL DEFAULT '',
    restic_snapshot_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    warnings JSONB NOT NULL DEFAULT '[]'::jsonb,
    units JSONB NOT NULL DEFAULT '[]'::jsonb,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    error TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

ALTER TABLE backup_snapshots ADD CONSTRAINT backup_snapshots_kind_check CHECK (kind IN ('system', 'application'));

ALTER TABLE backup_snapshots ADD CONSTRAINT backup_snapshots_mode_check CHECK (mode IN ('hot', 'cold'));

ALTER TABLE backup_snapshots ADD CONSTRAINT backup_snapshots_status_check CHECK (status IN ('succeeded', 'failed'));

CREATE INDEX backup_snapshots_started_at ON backup_snapshots (started_at DESC);

CREATE INDEX backup_snapshots_application_id ON backup_snapshots (application_id, started_at DESC);

CREATE TABLE restore_runs (
    id TEXT PRIMARY KEY,
    job_id TEXT REFERENCES jobs (id) ON DELETE SET NULL,
    application_id TEXT NOT NULL,
    snapshot_id TEXT NOT NULL,
    selected_units JSONB NOT NULL DEFAULT '[]'::jsonb,
    pre_backup_snapshot_id TEXT NOT NULL DEFAULT '',
    overwrite_units JSONB NOT NULL DEFAULT '[]'::jsonb,
    restart_policy JSONB NOT NULL DEFAULT '{}'::jsonb,
    phase TEXT NOT NULL,
    error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

ALTER TABLE restore_runs ADD CONSTRAINT restore_runs_phase_check CHECK (phase IN ('pre_backup', 'restoring', 'succeeded', 'failed'));

CREATE TABLE protection_status (
    id TEXT PRIMARY KEY,
    http_https TEXT NOT NULL DEFAULT 'unknown',
    ssh TEXT NOT NULL DEFAULT 'unknown',
    firewall TEXT NOT NULL DEFAULT 'unknown',
    detail TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO protection_status (id, http_https, ssh, firewall, detail)
VALUES ('default', 'unknown', 'unknown', 'unknown', '');

ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;

ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'rollback', 'stop', 'delete', 'publish', 'configure', 'volume_delete', 'backup', 'restore'));
