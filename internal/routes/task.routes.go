package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

const taskPath = "/workspaces/{id}/columns/{columnId}/tasks/{taskId}"

func TaskRoutes(api huma.API, h *handler.TaskHandler) {
	tags := []string{"task"}

	huma.Register(api, huma.Operation{
		OperationID:   "create-task",
		Method:        http.MethodPost,
		Path:          "/workspaces/{id}/columns/{columnId}/tasks",
		Summary:       "Create a task",
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, h.Create)

	huma.Register(api, huma.Operation{
		OperationID: "update-task",
		Method:      http.MethodPatch,
		Path:        taskPath,
		Summary:     "Update or move a task",
		Description: "Requires edit access on the workspace. A guest invited with 'edit' on the task may only " +
			"change its description.",
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, h.Update)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-task",
		Method:        http.MethodDelete,
		Path:          taskPath,
		Summary:       "Delete a task",
		Description:   "Soft-deletes a task.",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Delete)

	huma.Register(api, huma.Operation{
		OperationID: "list-task-assignees",
		Method:      http.MethodGet,
		Path:        taskPath + "/assignees",
		Summary:     "List a task's assignees",
		Description: "Members assigned to the task, followed by the guests who accepted an invitation on it " +
			"(is_guest).",
		Tags:   tags,
		Errors: []int{http.StatusNotFound},
	}, h.Assignees)

	huma.Register(api, huma.Operation{
		OperationID: "assign-task",
		Method:      http.MethodPost,
		Path:        taskPath + "/assignees",
		Summary:     "Assign a member to a task",
		Description: "Shows the member as working on the task. An assignment grants no access and changes no " +
			"role. The member must have access to the workspace. Requires edit access on the workspace.",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Assign)

	huma.Register(api, huma.Operation{
		OperationID:   "unassign-task",
		Method:        http.MethodDelete,
		Path:          taskPath + "/assignees/{memberId}",
		Summary:       "Unassign a member from a task",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Unassign)

	huma.Register(api, huma.Operation{
		OperationID: "list-task-roles",
		Method:      http.MethodGet,
		Path:        "/workspaces/{id}/tasks/roles",
		Summary:     "List the caller's resolved role for every task in a workspace",
		Description: "Lists the tasks the caller sees, with their role on each: every task with the same role " +
			"for a member ('edit' if they may modify tasks), only the tasks shared with them for a guest, with " +
			"their guest role ('edit' then only allows changing the description).",
		Tags:   tags,
		Errors: []int{http.StatusNotFound},
	}, h.Roles)
}
