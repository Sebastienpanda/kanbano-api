package routes

import (
	"errors"
	"kanbano-api/internal/middleware"
	"kanbano-api/internal/utils"
	"maps"
	"net/http"
	"os"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

const bearerAuth = "BearerAuth"

var errNUL = errors.New("NUL character not allowed")

// newHumaAPI mounts the Huma API on r (the /api/v1 router). Its OpenAPI spec
// is generated from the handlers' input and output types, and served with
// its docs outside production: /api/v1/openapi.json, /api/v1/docs.
func newHumaAPI(r chi.Router) huma.API {
	// The handlers answer [] rather than null for an empty array (see
	// handler.list), so the spec declares arrays non-nullable. A nil slice
	// would still encode as null: initialise every slice sent in a response.
	huma.DefaultArrayNullable = false
	cfg := huma.DefaultConfig("Kanbano API", "1.0")
	cfg.Info.Description = "REST API of the Kanbano kanban app. Errors are answered as " +
		"application/problem+json: `detail` holds the message, `errors` the invalid fields."
	// Drops the default hook adding a $schema field and a Link header to the
	// responses.
	cfg.CreateHooks = nil
	cfg.Servers = []*huma.Server{{URL: "/api/v1"}}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		bearerAuth: {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	cfg.Formats = rejectNULFormats(cfg.Formats)
	cfg.Transformers = append(cfg.Transformers, recordError)
	cfg.DocsRenderer = huma.DocsRendererScalar
	cfg.DocsRendererConfig = map[string]any{
		"theme":    "purple",
		"darkMode": true,
		// Drops the "Open API Client" button and the "Ask AI" assistant.
		"hideClientButton": true,
		"agent":            map[string]any{"disabled": true},
	}
	if os.Getenv("APP_ENV") == "production" {
		cfg.OpenAPIPath, cfg.DocsPath, cfg.SchemasPath = "", "", ""
	}
	return humachi.New(r, cfg)
}

// rejectNULFormats returns a copy of formats whose JSON decoding refuses a
// body holding a NUL character, which PostgreSQL rejects in a text value
// (400 instead of a 500 in the query).
func rejectNULFormats(formats map[string]huma.Format) map[string]huma.Format {
	formats = maps.Clone(formats)
	for _, name := range []string{"application/json", "json"} {
		format := formats[name]
		unmarshal := format.Unmarshal
		format.Unmarshal = func(data []byte, v any) error {
			if err := unmarshal(data, v); err != nil {
				return err
			}
			if utils.ContainsNUL(v) {
				return errNUL
			}
			return nil
		}
		formats[name] = format
	}
	return formats
}

// newProtectedGroup returns the operations group behind
// middleware.AuthRequired.
func newProtectedGroup(api huma.API) *huma.Group {
	group := huma.NewGroup(api)
	group.UseMiddleware(fromHTTP(middleware.AuthRequired))
	group.UseSimpleModifier(func(op *huma.Operation) {
		op.Security = []map[string][]string{{bearerAuth: {}}}
		op.Responses["401"] = textResponse("Missing or invalid token", "missing token", "invalid token")
		op.Responses["429"] = textResponse("Rate limit exceeded (10 req/s per IP, burst 30)", "too many requests")
	})
	return group
}

// textResponse documents a text/plain error answered by a middleware,
// outside of Huma.
func textResponse(description string, messages ...string) *huma.Response {
	enum := make([]any, len(messages))
	for i, m := range messages {
		enum[i] = m
	}
	return &huma.Response{
		Description: description,
		Content: map[string]*huma.MediaType{
			"text/plain": {Schema: &huma.Schema{Type: huma.TypeString, Enum: enum}},
		},
	}
}

// fromHTTP adapts a net/http middleware to a Huma one.
func fromHTTP(mw func(http.Handler) http.Handler) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		r, w := humachi.Unwrap(ctx)
		mw(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			next(huma.WithContext(ctx, r.Context()))
		})).ServeHTTP(w, r)
	}
}

// limitBody caps the request body at n bytes. Huma only applies
// Operation.MaxBodyBytes to the bodies it reads itself, not to a multipart
// form.
func limitBody(n int64) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		r, w := humachi.Unwrap(ctx)
		r.Body = http.MaxBytesReader(w, r.Body, n)
		next(ctx)
	}
}

// recordError records for NewRequestLogger the errors Huma answers by itself
// (validation...); those returned by the handlers are already recorded.
func recordError(ctx huma.Context, _ string, v any) (any, error) {
	if model, ok := v.(*huma.ErrorModel); ok {
		msg := model.Detail
		for _, detail := range model.Errors {
			msg += " | " + detail.Error()
		}
		middleware.SetErrorMessageContext(ctx.Context(), msg)
	}
	return v, nil
}
