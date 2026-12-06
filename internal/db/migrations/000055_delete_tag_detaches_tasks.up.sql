-- Supprimer un tag le retire des tâches qui le portent (tag_id à NULL).
ALTER TABLE tasks DROP CONSTRAINT tasks_tag_id_fkey;
ALTER TABLE tasks
    ADD CONSTRAINT tasks_tag_id_fkey
        FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE SET NULL;

-- Ce retrait n'est pas une modification de la tâche : il est fait par le
-- trigger de la clé étrangère (pg_trigger_depth() > 0), updated_at ne bouge
-- pas et la tâche garde sa place.
DROP TRIGGER tasks_updated_at ON tasks;
CREATE TRIGGER tasks_updated_at
    BEFORE UPDATE ON tasks
    FOR EACH ROW
    WHEN (pg_trigger_depth() = 0
          AND (to_jsonb(OLD) - 'position' - 'column_id' - 'updated_at' - 'updated_by')
              IS DISTINCT FROM
              (to_jsonb(NEW) - 'position' - 'column_id' - 'updated_at' - 'updated_by'))
    EXECUTE FUNCTION update_updated_at();
