-- Recherches récentes d'un utilisateur, proposées par le front pour relancer
-- une recherche sans la retaper. Une même recherche (casse, accents et
-- espaces autour ignorés) n'est gardée qu'une fois : la relancer remonte
-- simplement sa date.

CREATE TABLE search_history (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users(id),
    query            VARCHAR(100) NOT NULL,
    search_count     INTEGER NOT NULL DEFAULT 1,
    created_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    last_searched_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX search_history_user_query_unique
    ON search_history (user_id, search_normalize(btrim(query)));

CREATE INDEX search_history_user_last_searched_idx
    ON search_history (user_id, last_searched_at DESC);
