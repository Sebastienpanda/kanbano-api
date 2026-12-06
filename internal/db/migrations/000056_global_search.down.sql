DROP INDEX IF EXISTS tasks_description_search_idx;
DROP INDEX IF EXISTS tasks_name_search_idx;
DROP INDEX IF EXISTS columns_name_search_idx;
DROP INDEX IF EXISTS workspaces_description_search_idx;
DROP INDEX IF EXISTS workspaces_name_search_idx;

DROP FUNCTION IF EXISTS search_normalize(text);

-- pg_trgm reste utilisée par les index de 000040.
DROP EXTENSION IF EXISTS unaccent;
