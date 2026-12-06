package handler

import (
	"context"
	"errors"
	"kanbano-api/internal/models"
	"kanbano-api/internal/repository"

	"github.com/google/uuid"
)

const errTagNameTaken = "a tag with this name already exists"

type TagHandler struct {
	repo *repository.TagRepository
}

func NewTagHandler(repo *repository.TagRepository) *TagHandler {
	return &TagHandler{repo: repo}
}

type ListTagsInput struct {
	PaginationInput
}

func (h *TagHandler) List(ctx context.Context, in *ListTagsInput) (*ListOutput[models.Tag], error) {
	tags, err := h.repo.List(ctx, userIDFromContext(ctx), in.Limit, in.Offset)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(tags), nil
}

type CreateTagInput struct {
	Body struct {
		Name  string  `json:"name" minLength:"1" maxLength:"50" pattern:"\\S" doc:"Unique per user, case and surrounding spaces ignored"`
		Color *string `json:"color,omitempty" maxLength:"50"`
	}
}

func (h *TagHandler) Create(ctx context.Context, in *CreateTagInput) (*CreatedOutput, error) {
	tag, err := h.repo.Create(ctx, in.Body.Name, in.Body.Color, userIDFromContext(ctx))
	if errors.Is(err, repository.ErrTagNameTaken) {
		return nil, conflictError(ctx, errTagNameTaken)
	}
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return created(tag.ID), nil
}

type UpdateTagInput struct {
	ID   uuid.UUID `path:"id" doc:"Tag ID"`
	Body struct {
		Name  *string `json:"name,omitempty" minLength:"1" maxLength:"50" pattern:"\\S" doc:"Unique per user, case and surrounding spaces ignored"`
		Color *string `json:"color,omitempty" maxLength:"50"`
	}
}

func (h *TagHandler) Update(ctx context.Context, in *UpdateTagInput) (*UpdatedOutput, error) {
	_, err := h.repo.Update(ctx, in.ID, userIDFromContext(ctx), in.Body.Name, in.Body.Color)
	if errors.Is(err, repository.ErrTagNameTaken) {
		return nil, conflictError(ctx, errTagNameTaken)
	}
	if err != nil {
		return nil, repoError(ctx, err, "tag not found")
	}
	return updated(), nil
}

type DeleteTagInput struct {
	ID uuid.UUID `path:"id" doc:"Tag ID"`
}

func (h *TagHandler) Delete(ctx context.Context, in *DeleteTagInput) (*struct{}, error) {
	if err := h.repo.Delete(ctx, in.ID, userIDFromContext(ctx)); err != nil {
		return nil, repoError(ctx, err, "tag not found")
	}
	return nil, nil
}
