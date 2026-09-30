package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func ColumnRoutes(api huma.API, h *handler.ColumnHandler) {
	tags := []string{"column"}

	huma.Register(api, huma.Operation{
		OperationID: "list-column-names",
		Method:      http.MethodGet,
		Path:        "/workspaces/{id}/columns/names",
		Summary:     "List column names",
		Tags:        tags,
		Errors:      []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Names)

	huma.Register(api, huma.Operation{
		OperationID:   "create-column",
		Method:        http.MethodPost,
		Path:          "/workspaces/{id}/columns",
		Summary:       "Create a column",
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Create)

	huma.Register(api, huma.Operation{
		OperationID: "update-column",
		Method:      http.MethodPatch,
		Path:        "/workspaces/{id}/columns/{columnId}",
		Summary:     "Update or reorder a column",
		Tags:        tags,
		Errors:      []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Update)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-column",
		Method:        http.MethodDelete,
		Path:          "/workspaces/{id}/columns/{columnId}",
		Summary:       "Delete a column",
		Description:   "Soft-deletes a column.",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Delete)
}
