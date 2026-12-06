package repository

import (
	"context"
	"kanbano-api/internal/models"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// searchHistorySize is the number of recent searches kept per user.
const searchHistorySize = 20

type SearchRepository struct {
	db *pgxpool.Pool
}

func NewSearchRepository(db *pgxpool.Pool) *SearchRepository {
	return &SearchRepository{db: db}
}

// searchRow is a flat search hit, nested into a models.SearchResult.
type searchRow struct {
	Type          string
	ID            uuid.UUID
	Name          string
	Description   *string
	MatchedField  string
	Score         float64
	WorkspaceID   uuid.UUID
	WorkspaceName string
	ColumnID      *uuid.UUID
	ColumnName    *string
}

// escapeLike escapes the LIKE wildcards of s, so that it matches literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// searchScore is the relevance, from 0 to 1, of the field column (any SQL
// expression) for the search parameters of Search: the term $2 and its
// LIKE-escaped version $3, both normalized in the q CTE, and its words $4.
// 0 when the field does not match.
func searchScore(column string) string {
	f := "search_normalize(" + column + ")"
	return `COALESCE(CASE
			WHEN ` + f + ` = q.term THEN 1.0
			WHEN ` + f + ` LIKE q.pattern || '%' THEN 0.9
			WHEN ' ' || regexp_replace(` + f + `, '[^[:alnum:]]+', ' ', 'g') LIKE '% ' || q.pattern || '%' THEN 0.8
			WHEN ` + f + ` LIKE '%' || q.pattern || '%' THEN 0.7
			WHEN cardinality(q.words) > 1 AND NOT EXISTS (
				SELECT 1 FROM unnest(q.words) word WHERE ` + f + ` NOT LIKE '%' || word || '%'
			) THEN 0.6
			WHEN q.term <% ` + f + ` THEN 0.5 * word_similarity(q.term, ` + f + `)
		END, 0)`
}

// searchMatches filters the rows whose field column matches the search,
// written so that the trigram index on search_normalize(column) applies.
func searchMatches(column string) string {
	f := "search_normalize(" + column + ")"
	return `(` + f + ` LIKE '%' || q.pattern || '%'
			OR q.term <% ` + f + `
			OR (cardinality(q.words) > 1 AND NOT EXISTS (
				SELECT 1 FROM unnest(q.words) word WHERE ` + f + ` NOT LIKE '%' || word || '%'
			)))`
}

// Search searches the workspaces, columns and tasks user sees, in their
// name and description, case and accents ignored. A guest only searches the
// tasks shared with them (and their columns) in a workspace they are not a
// member of. The results are sorted by relevance, then most recently updated
// first.
func (r *SearchRepository) Search(ctx context.Context, userID uuid.UUID, query string, limit int) ([]models.SearchResult, error) {
	fields := strings.Fields(query)
	words := make([]string, len(fields))
	for i, w := range fields {
		words[i] = escapeLike(w)
	}

	rows, err := r.db.Query(ctx, `
		WITH q AS (
			SELECT search_normalize($2) AS term,
			       search_normalize($3) AS pattern,
			       ARRAY(SELECT search_normalize(w) FROM unnest($4::text[]) w) AS words
		),
		member_workspaces AS (
			SELECT workspace_id AS id FROM workspace_access WHERE user_id = $1
		),
		guest_tasks AS (
			SELECT task_id, column_id, workspace_id FROM task_guest_access WHERE user_id = $1
		),
		hits AS (
			SELECT 'workspace' AS type,
			       w.id,
			       w.name,
			       w.description,
			       w.id AS workspace_id,
			       w.name AS workspace_name,
			       NULL::uuid AS column_id,
			       NULL::text AS column_name,
			       `+searchScore("w.name")+` AS name_score,
			       `+searchScore("w.description")+` AS description_score,
			       COALESCE(w.updated_at, w.created_at) AS updated_at
			FROM workspaces w, q
			WHERE w.deleted_at IS NULL
			  AND (w.id IN (SELECT id FROM member_workspaces) OR w.id IN (SELECT workspace_id FROM guest_tasks))
			  AND (`+searchMatches("w.name")+` OR `+searchMatches("w.description")+`)

			UNION ALL

			SELECT 'column',
			       c.id,
			       c.name,
			       NULL,
			       w.id,
			       w.name,
			       NULL,
			       NULL,
			       `+searchScore("c.name")+`,
			       0,
			       COALESCE(c.updated_at, c.created_at)
			FROM columns c
			JOIN workspaces w ON w.id = c.workspace_id AND w.deleted_at IS NULL
			CROSS JOIN q
			WHERE c.deleted_at IS NULL
			  AND (w.id IN (SELECT id FROM member_workspaces) OR c.id IN (SELECT column_id FROM guest_tasks))
			  AND `+searchMatches("c.name")+`

			UNION ALL

			SELECT 'task',
			       t.id,
			       t.name,
			       t.description,
			       w.id,
			       w.name,
			       c.id,
			       c.name,
			       `+searchScore("t.name")+`,
			       `+searchScore("t.description")+`,
			       COALESCE(t.updated_at, t.created_at)
			FROM tasks t
			JOIN columns c ON c.id = t.column_id AND c.deleted_at IS NULL
			JOIN workspaces w ON w.id = c.workspace_id AND w.deleted_at IS NULL
			CROSS JOIN q
			WHERE t.deleted_at IS NULL
			  AND (w.id IN (SELECT id FROM member_workspaces) OR t.id IN (SELECT task_id FROM guest_tasks))
			  AND (`+searchMatches("t.name")+` OR `+searchMatches("t.description")+`)
		)
		SELECT type,
		       id,
		       name,
		       description,
		       CASE WHEN name_score >= description_score * 0.7 THEN 'name' ELSE 'description' END AS matched_field,
		       round(GREATEST(name_score, description_score * 0.7)::numeric, 3)::float8 AS score,
		       workspace_id,
		       workspace_name,
		       column_id,
		       column_name
		FROM hits
		ORDER BY score DESC, updated_at DESC, id
		LIMIT $5
		`,
		userID,
		query,
		escapeLike(query),
		words,
		limit)
	if err != nil {
		return nil, err
	}
	hits, err := pgx.CollectRows(rows, pgx.RowToStructByName[searchRow])
	if err != nil {
		return nil, err
	}

	results := make([]models.SearchResult, len(hits))
	for i, h := range hits {
		results[i] = models.SearchResult{
			Type:         h.Type,
			ID:           h.ID,
			Name:         h.Name,
			Description:  h.Description,
			MatchedField: h.MatchedField,
			Score:        h.Score,
			Workspace:    models.SearchWorkspaceRef{ID: h.WorkspaceID, Name: h.WorkspaceName},
		}
		if h.ColumnID != nil {
			results[i].Column = &models.SearchColumnRef{ID: *h.ColumnID, Name: derefStr(h.ColumnName)}
		}
	}
	return results, nil
}

// ListHistory returns user's recent searches, most recent first.
func (r *SearchRepository) ListHistory(ctx context.Context, userID uuid.UUID, limit int) ([]models.SearchHistoryEntry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, query, search_count, created_at, last_searched_at
		FROM search_history
		WHERE user_id = $1
		ORDER BY last_searched_at DESC
		LIMIT $2
		`,
		userID,
		limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[models.SearchHistoryEntry])
}

// SaveHistory records a search of user: a search already recorded (case,
// accents and surrounding spaces ignored) moves back to the top and takes
// the new spelling. Only the searchHistorySize most recent ones are kept.
func (r *SearchRepository) SaveHistory(ctx context.Context, userID uuid.UUID, query string) (models.SearchHistoryEntry, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return models.SearchHistoryEntry{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit

	entry, err := queryStruct[models.SearchHistoryEntry](ctx, tx, `
		INSERT INTO search_history (user_id, query)
		VALUES ($1, btrim($2))
		ON CONFLICT (user_id, search_normalize(btrim(query))) DO UPDATE
		SET query            = EXCLUDED.query,
		    search_count     = search_history.search_count + 1,
		    last_searched_at = NOW()
		RETURNING id, query, search_count, created_at, last_searched_at
		`,
		userID,
		query)
	if err != nil {
		return entry, err
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM search_history
		WHERE user_id = $1
		  AND id NOT IN (
			SELECT id FROM search_history
			WHERE user_id = $1
			ORDER BY last_searched_at DESC
			LIMIT $2
		  )
		`,
		userID,
		searchHistorySize); err != nil {
		return entry, err
	}
	return entry, tx.Commit(ctx)
}

// DeleteHistory deletes one of user's recent searches. pgx.ErrNoRows when
// it does not exist.
func (r *SearchRepository) DeleteHistory(ctx context.Context, id, userID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM search_history WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ClearHistory deletes all of user's recent searches.
func (r *SearchRepository) ClearHistory(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM search_history WHERE user_id = $1`, userID)
	return err
}
