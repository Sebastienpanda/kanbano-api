-- Un utilisateur ne peut pas avoir deux tags de même nom, casse et espaces
-- autour ignorés : "Bug", "bug" et " BUG " sont le même tag. Remplace la
-- contrainte UNIQUE (created_by, name), sensible à la casse.

CREATE UNIQUE INDEX tags_created_by_name_unique
    ON tags (created_by, lower(btrim(name)));

ALTER TABLE tags DROP CONSTRAINT tags_created_by_name_key;
