ALTER TABLE tags ADD CONSTRAINT tags_created_by_name_key UNIQUE (created_by, name);

DROP INDEX IF EXISTS tags_created_by_name_unique;
