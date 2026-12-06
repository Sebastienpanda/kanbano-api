-- Ordre des tâches d'une colonne (remplace le tri par statut de 000042) :
-- - une tâche créée ou réellement modifiée passe en tête de sa colonne ;
-- - un déplacement par l'utilisateur (reorder, changement de colonne) est
--   appliqué tel quel par l'API et n'est jamais retrié.
-- "position" reste numérotée de 0 à n-1.

-- updated_at ne bouge que sur une vraie modification : ni un changement de
-- position (renumérotage, reorder) ni un changement de colonne ne comptent.
DROP TRIGGER tasks_updated_at ON tasks;
CREATE TRIGGER tasks_updated_at
    BEFORE UPDATE ON tasks
    FOR EACH ROW
    WHEN ((to_jsonb(OLD) - 'position' - 'column_id' - 'updated_at' - 'updated_by')
          IS DISTINCT FROM
          (to_jsonb(NEW) - 'position' - 'column_id' - 'updated_at' - 'updated_by'))
    EXECUTE FUNCTION update_updated_at();

DROP TRIGGER tasks_resequence_after_insert ON tasks;
DROP TRIGGER tasks_resequence_after_status_update ON tasks;
DROP FUNCTION tasks_resequence_column_on_status_change();
DROP FUNCTION tasks_resequence_column(UUID);
DROP FUNCTION task_status_rank(task_status);

-- Renumérote la colonne en gardant l'ordre courant, p_first_id en tête.
CREATE FUNCTION tasks_resequence_column(p_column_id UUID, p_first_id UUID DEFAULT NULL)
RETURNS VOID AS $$
BEGIN
    WITH ordered AS (
        SELECT id,
               ROW_NUMBER() OVER (
                   ORDER BY id IS NOT DISTINCT FROM p_first_id DESC,
                            position,
                            created_at DESC,
                            id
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

-- Tâche créée, modifiée ou restaurée : en tête. Tâche supprimée : on referme
-- le trou.
CREATE FUNCTION tasks_move_to_top()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.deleted_at IS NULL THEN
        PERFORM tasks_resequence_column(NEW.column_id, NEW.id);
    ELSE
        PERFORM tasks_resequence_column(NEW.column_id);
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER tasks_move_to_top_after_insert
    AFTER INSERT ON tasks
    FOR EACH ROW
    WHEN (NEW.deleted_at IS NULL)
    EXECUTE FUNCTION tasks_move_to_top();

-- Le renumérotage ne change que "position" : il ne se redéclenche pas.
CREATE TRIGGER tasks_move_to_top_after_update
    AFTER UPDATE ON tasks
    FOR EACH ROW
    WHEN (OLD.updated_at IS DISTINCT FROM NEW.updated_at)
    EXECUTE FUNCTION tasks_move_to_top();

-- Données existantes : de la plus récemment modifiée à la plus ancienne, sans
-- toucher workspaces.updated_at.
ALTER TABLE tasks DISABLE TRIGGER tasks_touch_workspace_updated_at;
WITH ordered AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY column_id
               ORDER BY COALESCE(updated_at, created_at) DESC, id
           ) - 1 AS new_position
    FROM tasks
    WHERE deleted_at IS NULL
)
UPDATE tasks t
SET position = ordered.new_position
FROM ordered
WHERE t.id = ordered.id
  AND t.position IS DISTINCT FROM ordered.new_position;
ALTER TABLE tasks ENABLE TRIGGER tasks_touch_workspace_updated_at;
