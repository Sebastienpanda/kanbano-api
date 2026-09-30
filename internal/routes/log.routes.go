package routes

import (
	"kanbano-api/internal/handler"
	"kanbano-api/internal/middleware"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func LogRoutes(api huma.API, h *handler.LogHandler) {
	admin := huma.NewGroup(api)
	admin.UseMiddleware(fromHTTP(middleware.AdminRequired))
	admin.UseSimpleModifier(func(op *huma.Operation) {
		op.Responses["403"] = textResponse("Caller is not an administrator", "forbidden")
	})

	huma.Register(admin, huma.Operation{
		OperationID: "list-logs",
		Method:      http.MethodGet,
		Path:        "/admin/logs",
		Summary:     "List request/error logs (admin only)",
		Tags:        []string{"log"},
	}, h.List)
}
