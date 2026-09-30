package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func WorkspaceRoutes(api huma.API, h *handler.WorkspaceHandler) {
	tags := []string{"workspace"}

	huma.Register(api, huma.Operation{
		OperationID: "list-workspaces",
		Method:      http.MethodGet,
		Path:        "/workspaces",
		Summary:     "List workspaces",
		Description: "Lists the current user's workspaces. The response shape depends on which query params are set " +
			"(checked in this order): 1) q set: []WorkspaceSearchResult (search results); 2) view=names: " +
			"[]WorkspaceName (id and name only); 3) view=recent: []Workspace (most recently accessed, unpaginated); " +
			"4) none of the above: []Workspace, paginated via limit/offset.",
		Tags:   tags,
		Errors: []int{http.StatusBadRequest},
	}, h.List)

	huma.Register(api, huma.Operation{
		OperationID: "create-workspace",
		Method:      http.MethodPost,
		Path:        "/workspaces",
		Summary:     "Create a workspace",
		Description: "Creates a private workspace in the organisation the caller owns. Only an organisation owner " +
			"may create one (403 for a user who owns no organisation, e.g. after deleting it).",
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusForbidden},
	}, h.Create)

	huma.Register(api, huma.Operation{
		OperationID: "get-workspace",
		Method:      http.MethodGet,
		Path:        "/workspaces/{id}",
		Summary:     "Get a workspace",
		Description: "Gets a workspace's full detail (columns and tasks included). A guest only gets the tasks " +
			"shared with them (and their columns), and no members.",
		Tags:   tags,
		Errors: []int{http.StatusNotFound},
	}, h.Get)

	huma.Register(api, huma.Operation{
		OperationID: "update-workspace",
		Method:      http.MethodPatch,
		Path:        "/workspaces/{id}",
		Summary:     "Update a workspace",
		Description: "Updates name/description and, in the same transaction, the access of each listed member on " +
			"this workspace: visibility ('private' removes the member's access, 'public' grants it) and/or role " +
			"('view' or 'edit'). For each member, an omitted field keeps its current value, or its default " +
			"('private' / 'view') if the member had no access yet: to add a member, send visibility 'public'. " +
			"Allowed for the organisation owner, or an admin the workspace is shared with (403 for other users " +
			"who see the workspace, 404 for the others). An admin only manages members, never another admin or " +
			"the owner; nobody changes their own access (403). Every listed member must belong to the " +
			"organisation (404 otherwise). Nothing is changed when a check fails.",
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Update)

	huma.Register(api, huma.Operation{
		OperationID: "delete-workspace",
		Method:      http.MethodDelete,
		Path:        "/workspaces/{id}",
		Summary:     "Delete a workspace",
		Description: "Soft-deletes a workspace, along with its columns and tasks. Only the organisation owner may " +
			"call this (403 for other users who see the workspace, 404 for the others).",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Delete)
}
