package handler

import (
	"context"
	"kanbano-api/internal/models"
	"kanbano-api/internal/repository"
)

type LogHandler struct {
	repo *repository.LogRepository
}

func NewLogHandler(repo *repository.LogRepository) *LogHandler {
	return &LogHandler{repo: repo}
}

type ListLogsInput struct {
	Level string `query:"level" enum:"info,warning,error" doc:"Log level"`
	PaginationInput
}

func (h *LogHandler) List(ctx context.Context, in *ListLogsInput) (*ListOutput[models.Log], error) {
	var level *string
	if in.Level != "" {
		level = &in.Level
	}

	logs, err := h.repo.List(ctx, level, in.Limit, in.Offset)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(logs), nil
}
