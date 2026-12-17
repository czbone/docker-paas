-- Application delete removes local image tags through a job.
-- Semicolons appear only at the end of statements.

ALTER TABLE jobs DROP CONSTRAINT jobs_type_check;

ALTER TABLE jobs ADD CONSTRAINT jobs_type_check CHECK (type IN ('deploy', 'rollback', 'stop', 'delete'));
