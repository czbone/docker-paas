-- Application names are unique after trimming.
-- Semicolons appear only at the end of statements.

ALTER TABLE applications ADD CONSTRAINT applications_name_key UNIQUE (name);
