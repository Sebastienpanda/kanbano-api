package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func UsersRoutes(api huma.API, h *handler.UserHandler) {
	tags := []string{"user"}

	huma.Register(api, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
		Summary:     "Get the current user",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound},
	}, h.Me)

	huma.Register(api, huma.Operation{
		OperationID: "update-me",
		Method:      http.MethodPatch,
		Path:        "/me",
		Summary:     "Update the current user",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound},
	}, h.UpdateMe)

	huma.Register(api, huma.Operation{
		OperationID: "upload-avatar",
		Method:      http.MethodPut,
		Path:        "/me/avatar",
		Summary:     "Upload the current user's avatar",
		Description: "Multipart upload, form field \"file\" (max 5 MiB). Generates AVIF/WebP/PNG derivatives.",
		Tags:        tags,
		Middlewares: huma.Middlewares{limitBody(handler.MaxAvatarUpload)},
		Errors:      []int{http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable},
	}, h.UploadAvatar)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-avatar",
		Method:        http.MethodDelete,
		Path:          "/me/avatar",
		Summary:       "Delete the current user's avatar",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound, http.StatusServiceUnavailable},
	}, h.DeleteAvatar)
}
