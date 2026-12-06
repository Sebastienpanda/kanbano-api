package handler

import (
	"context"
	"errors"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/middleware"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/samber/oops"
)

const errDomain = "handler"

// The helpers below return the error a handler answers with, and record it
// for NewRequestLogger. They each call middleware.SetErrorDetailContext
// directly, so that the recorded file:line is their caller.

func badRequestError(ctx context.Context, msg string) error {
	middleware.SetErrorDetailContext(ctx, msg)
	return huma.Error400BadRequest(msg)
}

func forbiddenError(ctx context.Context, msg string) error {
	middleware.SetErrorDetailContext(ctx, msg)
	return huma.Error403Forbidden(msg)
}

func notFoundError(ctx context.Context, msg string) error {
	middleware.SetErrorDetailContext(ctx, msg)
	return huma.Error404NotFound(msg)
}

func conflictError(ctx context.Context, msg string) error {
	middleware.SetErrorDetailContext(ctx, msg)
	return huma.Error409Conflict(msg)
}

func goneError(ctx context.Context, msg string) error {
	middleware.SetErrorDetailContext(ctx, msg)
	return huma.Error410Gone(msg)
}

func unprocessableError(ctx context.Context, msg string) error {
	middleware.SetErrorDetailContext(ctx, msg)
	return huma.Error422UnprocessableEntity(msg)
}

func unavailableError(ctx context.Context, msg string) error {
	middleware.SetErrorDetailContext(ctx, msg)
	return huma.Error503ServiceUnavailable(msg)
}

func internalError(ctx context.Context, err error) error {
	wrapped := oops.
		In(errDomain).
		Code("internal_server_error").
		Public("internal server error").
		Wrapf(err, "unhandled error in request")

	logging.Logger.Error("internal server error", slog.Any("error", wrapped))
	middleware.SetErrorDetailFromErrorContext(ctx, wrapped)
	return huma.Error500InternalServerError(oops.GetPublic(wrapped, "internal server error"))
}

// repoError answers a repository error: a 404 with notFoundMsg when no row
// matched, a 500 otherwise.
func repoError(ctx context.Context, err error, notFoundMsg string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFoundError(ctx, notFoundMsg)
	}
	return internalError(ctx, err)
}

func safeGo(fn func()) {
	go func() {
		err := oops.
			In(errDomain).
			Code("panic_recovered").
			Recover(fn)
		if err != nil {
			logging.Logger.Error("recovered panic in background task", slog.Any("error", err))
		}
	}()
}
