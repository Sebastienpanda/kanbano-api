package middleware

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"

	"github.com/samber/oops"
)

const errorDetailKey contextKey = "error_detail"

// ErrorDetail captures the business context of an error (message + file/line
// of the call site, and where applicable the code and structured context of
// an oops error) so that NewRequestLogger can persist a rich log without
// each handler having to handle persistence itself.
type ErrorDetail struct {
	Message string
	File    string
	Line    int
	Code    string
	Context map[string]any
	// UserID is set by AuthRequired: the user_id it puts in the context only
	// reaches the handlers, not NewRequestLogger.
	UserID string
}

// WithErrorDetail attaches an empty, mutable ErrorDetail to the request
// context. Called once by NewRequestLogger, at the top of the chain.
func WithErrorDetail(r *http.Request) (*http.Request, *ErrorDetail) {
	detail := &ErrorDetail{}
	return r.WithContext(context.WithValue(r.Context(), errorDetailKey, detail)), detail
}

// ErrorDetailFromContext returns the ErrorDetail attached by WithErrorDetail,
// or nil if there isn't one (e.g. request handled outside NewRequestLogger).
func ErrorDetailFromContext(r *http.Request) *ErrorDetail {
	return errorDetailFromCtx(r.Context())
}

func errorDetailFromCtx(ctx context.Context) *ErrorDetail {
	detail, _ := ctx.Value(errorDetailKey).(*ErrorDetail)
	return detail
}

// SetErrorDetail is called by the handlers' error helpers
// (badRequest, notFound, conflict, unprocessableEntity, serverError) to
// record the message and the exact file:line where the error was decided.
func SetErrorDetail(r *http.Request, message string) {
	setErrorDetail(r.Context(), message)
}

// SetErrorDetailContext is SetErrorDetail for the Huma handlers, which only
// get the request context.
func SetErrorDetailContext(ctx context.Context, message string) {
	setErrorDetail(ctx, message)
}

// setErrorDetail skips 3 frames: itself, the exported wrapper and the
// handler's error helper, to land on the handler.
func setErrorDetail(ctx context.Context, message string) {
	detail := errorDetailFromCtx(ctx)
	if detail == nil {
		return
	}
	detail.Message = message
	if _, file, line, ok := runtime.Caller(3); ok {
		detail.File = filepath.Base(file)
		detail.Line = line
	}
}

// SetErrorDetailFromError does the same job as SetErrorDetail, but for an
// oops error: it additionally enriches the ErrorDetail with the code and
// structured context (attributes .With/.Tags/...) so that this context ends
// up in logs.metadata and stays filterable on the frontend, not just in the
// slog logs. Only called by serverError, at the same nesting level as
// SetErrorDetail (hence the same Caller(2)).
func SetErrorDetailFromError(r *http.Request, err error) {
	setErrorDetailFromError(r.Context(), err)
}

// SetErrorDetailFromErrorContext is SetErrorDetailFromError for the Huma
// handlers, which only get the request context.
func SetErrorDetailFromErrorContext(ctx context.Context, err error) {
	setErrorDetailFromError(ctx, err)
}

// SetErrorMessageContext records message as the error of the request when
// none was recorded yet. Called for the errors Huma answers by itself
// (validation...), which have no call site in a handler.
func SetErrorMessageContext(ctx context.Context, message string) {
	detail := errorDetailFromCtx(ctx)
	if detail == nil || detail.Message != "" {
		return
	}
	detail.Message = message
}

// setErrorDetailFromError skips 3 frames: itself, the exported wrapper and
// the handler's error helper, to land on the handler.
func setErrorDetailFromError(ctx context.Context, err error) {
	detail := errorDetailFromCtx(ctx)
	if detail == nil {
		return
	}
	detail.Message = err.Error()
	if _, file, line, ok := runtime.Caller(3); ok {
		detail.File = filepath.Base(file)
		detail.Line = line
	}
	if oopsErr, ok := oops.AsOops(err); ok {
		if code := oopsErr.Code(); code != nil {
			detail.Code = fmt.Sprint(code)
		}
		detail.Context = oopsErr.Context()
	}
}
