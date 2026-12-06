-- Recherche globale (SearchRepository) sur les workspaces, colonnes et
-- tâches : insensible à la casse et aux accents ("tache" trouve "Tâche").
-- unaccent() n'est pas IMMUTABLE (son dictionnaire peut changer), il ne peut
-- donc pas servir dans un index : search_normalize l'enveloppe en fixant le
-- dictionnaire.

CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE FUNCTION search_normalize(text)
RETURNS text AS $$
    SELECT public.unaccent('public.unaccent'::regdictionary, lower($1))
$$ LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT;

-- Index trigrammes utilisés par les LIKE '%...%' (3 caractères et plus) et
-- par l'opérateur de similarité <% (fautes de frappe).
CREATE INDEX workspaces_name_search_idx ON workspaces USING gin (search_normalize(name) gin_trgm_ops);
CREATE INDEX workspaces_description_search_idx ON workspaces USING gin (search_normalize(description) gin_trgm_ops);
CREATE INDEX columns_name_search_idx ON columns USING gin (search_normalize(name) gin_trgm_ops);
CREATE INDEX tasks_name_search_idx ON tasks USING gin (search_normalize(name) gin_trgm_ops);
CREATE INDEX tasks_description_search_idx ON tasks USING gin (search_normalize(description) gin_trgm_ops);
