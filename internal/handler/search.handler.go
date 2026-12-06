package handler

import (
	"context"
	"kanbano-api/internal/models"
	"kanbano-api/internal/repository"

	"github.com/google/uuid"
)

type SearchHandler struct {
	repo *repository.SearchRepository
}

func NewSearchHandler(repo *repository.SearchRepository) *SearchHandler {
	return &SearchHandler{repo: repo}
}

type SearchInput struct {
	Q     string `query:"q" required:"true" minLength:"1" maxLength:"100" pattern:"\\S" doc:"Words or beginnings of words, case and accents ignored"`
	Limit int    `query:"limit" default:"20" minimum:"1" maximum:"50" doc:"Maximum number of results"`
}

func (h *SearchHandler) Search(ctx context.Context, in *SearchInput) (*ListOutput[models.SearchResult], error) {
	results, err := h.repo.Search(ctx, userIDFromContext(ctx), in.Q, in.Limit)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(results), nil
}

type ListSearchHistoryInput struct {
	Limit int `query:"limit" default:"10" minimum:"1" maximum:"20" doc:"Maximum number of searches"`
}

func (h *SearchHandler) ListHistory(ctx context.Context, in *ListSearchHistoryInput) (*ListOutput[models.SearchHistoryEntry], error) {
	entries, err := h.repo.ListHistory(ctx, userIDFromContext(ctx), in.Limit)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(entries), nil
}

type SaveSearchHistoryInput struct {
	Body struct {
		Query string `json:"query" minLength:"1" maxLength:"100" pattern:"\\S"`
	}
}

func (h *SearchHandler) SaveHistory(ctx context.Context, in *SaveSearchHistoryInput) (*JSONOutput[models.SearchHistoryEntry], error) {
	entry, err := h.repo.SaveHistory(ctx, userIDFromContext(ctx), in.Body.Query)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return jsonBody(entry), nil
}

type DeleteSearchHistoryInput struct {
	ID uuid.UUID `path:"id" doc:"Search history entry ID"`
}

func (h *SearchHandler) DeleteHistory(ctx context.Context, in *DeleteSearchHistoryInput) (*struct{}, error) {
	if err := h.repo.DeleteHistory(ctx, in.ID, userIDFromContext(ctx)); err != nil {
		return nil, repoError(ctx, err, "search not found")
	}
	return nil, nil
}

func (h *SearchHandler) ClearHistory(ctx context.Context, _ *struct{}) (*struct{}, error) {
	if err := h.repo.ClearHistory(ctx, userIDFromContext(ctx)); err != nil {
		return nil, internalError(ctx, err)
	}
	return nil, nil
}
