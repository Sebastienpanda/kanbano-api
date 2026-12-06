package repository

import (
	"context"
	"errors"
	"kanbano-api/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrTagNameTaken means the user already has a tag of that name, case and
// surrounding spaces ignored.
var ErrTagNameTaken = errors.New("tag: name already taken")

// tagNameTaken maps the unique violation of tags_created_by_name_unique to
// ErrTagNameTaken.
func tagNameTaken(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrTagNameTaken
	}
	return err
}

type TagRepository struct {
	db *pgxpool.Pool
}

func NewTagRepository(db *pgxpool.Pool) *TagRepository {
	return &TagRepository{db: db}
}

func (r *TagRepository) List(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.Tag, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, name, color, created_by, updated_by, deleted_by, created_at, updated_at
		FROM tags
		WHERE created_by = $1
		ORDER BY name
		LIMIT $2 OFFSET $3
		`,
		userID,
		limit,
		offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[models.Tag])
}

func (r *TagRepository) Create(ctx context.Context, name string, color *string, userID uuid.UUID) (models.Tag, error) {
	tag, err := queryStruct[models.Tag](ctx, r.db, `
		INSERT INTO tags (name, color, created_by)
		VALUES (btrim($1), $2, $3)
		RETURNING id, name, color, created_by, updated_by, deleted_by, created_at, updated_at
		`,
		name,
		color,
		userID)
	return tag, tagNameTaken(err)
}

func (r *TagRepository) Update(ctx context.Context, id, userID uuid.UUID, name, color *string) (models.Tag, error) {
	tag, err := queryStruct[models.Tag](ctx, r.db, `
		UPDATE tags
		SET name       = COALESCE(btrim($1), name),
		    color      = COALESCE($2, color),
		    updated_by = $4,
		    updated_at = NOW()
		WHERE id = $3 AND created_by = $4
		RETURNING id, name, color, created_by, updated_by, deleted_by, created_at, updated_at
		`,
		name,
		color,
		id,
		userID)
	return tag, tagNameTaken(err)
}

// Delete removes the user's tag. The tasks carrying it lose it
// (tasks_tag_id_fkey ON DELETE SET NULL) and keep their place.
func (r *TagRepository) Delete(ctx context.Context, id, userID uuid.UUID) error {
	res, err := r.db.Exec(ctx, `
		DELETE FROM tags
		WHERE id = $1 AND created_by = $2
		`,
		id,
		userID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// GetOrCreate returns the user's tag of that name, case and surrounding
// spaces ignored, creating it when there is none.
func (r *TagRepository) GetOrCreate(ctx context.Context, userID uuid.UUID, name string) (models.Tag, error) {
	return queryStruct[models.Tag](ctx, r.db, `
		INSERT INTO tags (name, created_by)
		VALUES (btrim($1), $2)
		ON CONFLICT (created_by, lower(btrim(name)))
		    DO UPDATE SET name = tags.name
		RETURNING id, name, color, created_by, updated_by, deleted_by, created_at, updated_at
		`,
		name,
		userID)
}

func (r *TagRepository) GetByID(ctx context.Context, id uuid.UUID) (models.TagName, error) {
	return queryStruct[models.TagName](ctx, r.db, `
		SELECT id,
		       name,
		       color
		FROM tags
		WHERE id = $1
		`,
		id)
}

func (r *TagRepository) Exists(ctx context.Context, id, userID uuid.UUID) (bool, error) {
	var exists bool
	row := r.db.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM tags
			WHERE id = $1
			  AND created_by = $2
		)
		`,
		id,
		userID)
	err := row.Scan(&exists)
	return exists, err
}
