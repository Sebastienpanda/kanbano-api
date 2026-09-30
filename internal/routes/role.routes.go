package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func RoleRoutes(api huma.API, h *handler.RoleHandler) {
	tags := []string{"role"}

	huma.Register(api, huma.Operation{
		OperationID: "get-role",
		Method:      http.MethodGet,
		Path:        "/roles",
		Summary:     "Get the caller's effective role for a scope",
		Description: "Returns the caller's effective role at a given point in time. With organisation_id set, " +
			"returns their role in that organisation ('owner', 'admin' or 'member'; 404 if they do not belong to " +
			"it). With workspace_id set, returns their workspace role: 'edit' if they may modify columns and " +
			"tasks, 'view' otherwise (always 'view' for a guest). With task_id as well, returns their role on " +
			"that task: the workspace role for a member, the invitation role for a guest ('edit' then only " +
			"allows changing the description).",
		Tags:   tags,
		Errors: []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound},
	}, h.Role)

	huma.Register(api, huma.Operation{
		OperationID: "get-workspace-abilities",
		Method:      http.MethodGet,
		Path:        "/workspaces/{id}/abilities",
		Summary:     "Get the caller's CASL abilities for a workspace",
		Description: "Returns the caller's permissions on the workspace as a list of CASL rules " +
			"(action/subject/fields/conditions), consumable directly by @casl/ability's " +
			"createMongoAbility(rules) on the Angular side. Actions: read, create, update, delete on Workspace, " +
			"Column and Task, plus share (manage the members' access) on Workspace, and assign and invite " +
			"(guests) on Task. A guest gets read on the Workspace and on each task shared with them, and update " +
			"restricted to the description field on the tasks they were invited to with 'edit'.",
		Tags:   tags,
		Errors: []int{http.StatusNotFound},
	}, h.Abilities)

	huma.Register(api, huma.Operation{
		OperationID: "set-workspace-member-role",
		Method:      http.MethodPut,
		Path:        "/workspaces/{id}/members/{memberID}/role",
		Summary:     "Override a member's visibility and/or role on a workspace",
		Description: "Sets whether this workspace is visible to the member ('private', the default, or " +
			"'public') and/or their role on it ('view', the default, or 'edit'). Both fields are optional and " +
			"independent; omitting one leaves it unchanged (or at its default if this is the member's first " +
			"override on this workspace). Allowed for the organisation owner, or an admin the workspace is " +
			"shared with; an admin only manages members, never another admin or the owner, and nobody changes " +
			"their own access. The member must belong to the organisation. Same effect as " +
			"PATCH /workspaces/{id} with a single entry in members.",
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, h.SetWorkspaceRole)
}
