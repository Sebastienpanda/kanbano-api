DROP TRIGGER tasks_updated_at ON tasks;
CREATE TRIGGER tasks_updated_at
    BEFORE UPDATE ON tasks
    FOR EACH ROW
    WHEN ((to_jsonb(OLD) - 'position' - 'column_id' - 'updated_at' - 'updated_by')
          IS DISTINCT FROM
          (to_jsonb(NEW) - 'position' - 'column_id' - 'updated_at' - 'updated_by'))
    EXECUTE FUNCTION update_updated_at();

ALTER TABLE tasks DROP CONSTRAINT tasks_tag_id_fkey;
ALTER TABLE tasks
    ADD CONSTRAINT tasks_tag_id_fkey
        FOREIGN KEY (tag_id) REFERENCES tags(id);
