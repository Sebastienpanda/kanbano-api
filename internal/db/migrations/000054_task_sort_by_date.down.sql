DROP TRIGGER IF EXISTS tasks_move_to_top_after_update ON tasks;
DROP TRIGGER IF EXISTS tasks_move_to_top_after_insert ON tasks;
DROP FUNCTION IF EXISTS tasks_move_to_top();
DROP FUNCTION IF EXISTS tasks_resequence_column(UUID, UUID);

DROP TRIGGER IF EXISTS tasks_updated_at ON tasks;
CREATE TRIGGER tasks_updated_at
    BEFORE UPDATE ON tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at();

-- Tri de 000042, par statut.
CREATE OR REPLACE FUNCTION task_status_rank(p_status task_status)
RETURNS SMALLINT AS $$
BEGIN
    RETURN CASE p_status
        WHEN 'À faire' THEN 0
        WHEN 'En cours' THEN 1
        WHEN 'Terminé' THEN 2
    END;
END;
$$ LANGUAGE plpgsql IMMUTABLE;

CREATE OR REPLACE FUNCTION tasks_resequence_column(p_column_id UUID)
RETURNS VOID AS $$
BEGIN
    WITH ordered AS (
        SELECT id,
               ROW_NUMBER() OVER (
                   ORDER BY task_status_rank(status), position, created_at
               ) - 1 AS new_position
        FROM tasks
        WHERE column_id = p_column_id
          AND deleted_at IS NULL
    )
    UPDATE tasks t
    SET position = ordered.new_position
    FROM ordered
    WHERE t.id = ordered.id
      AND t.position IS DISTINCT FROM ordered.new_position;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION tasks_resequence_column_on_status_change()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM tasks_resequence_column(NEW.column_id);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER tasks_resequence_after_status_update
    AFTER UPDATE OF status ON tasks
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION tasks_resequence_column_on_status_change();

CREATE TRIGGER tasks_resequence_after_insert
    AFTER INSERT ON tasks
    FOR EACH ROW
    WHEN (NEW.deleted_at IS NULL)
    EXECUTE FUNCTION tasks_resequence_column_on_status_change();
