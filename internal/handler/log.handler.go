package handler

import (
	"context"
	"kanbano-api/internal/models"
	"kanbano-api/internal/repository"
	"strings"
)

type LogHandler struct {
	repo *repository.LogRepository
}

func NewLogHandler(repo *repository.LogRepository) *LogHandler {
	return &LogHandler{repo: repo}
}

type ListLogsInput struct {
	Level  string `query:"level" enum:"info,warning,error" doc:"Log level"`
	Search string `query:"search" maxLength:"200" doc:"Case-insensitive search in message and source (e.g. \"POST /api/v1/tags\", \"tag not found\")"`
	PaginationInput
}

func (h *LogHandler) List(ctx context.Context, in *ListLogsInput) (*ListOutput[models.Log], error) {
	var level *string
	if in.Level != "" {
		level = &in.Level
	}

	var search *string
	if s := strings.TrimSpace(in.Search); s != "" {
		search = &s
	}

	logs, err := h.repo.List(ctx, level, search, in.Limit, in.Offset)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(logs), nil
}
