package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func TaskGuestRoutes(api huma.API, h *handler.TaskGuestHandler) {
	tags := []string{"task"}
	manageDoc := " Allowed for the organisation owner, or an admin the workspace is shared with."

	huma.Register(api, huma.Operation{
		OperationID: "invite-task-guest",
		Method:      http.MethodPost,
		Path:        taskPath + "/guests",
		Summary:     "Invite an external guest to a task",
		Description: "Invites someone by email to a single task, without granting any organisation membership. " +
			"They can accept even without an existing Kanbano account. The invitation expires after 7 days; " +
			"inviting the same email again replaces an expired invitation." + manageDoc,
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
	}, h.Invite)

	huma.Register(api, huma.Operation{
		OperationID: "list-sent-task-guest-invitations",
		Method:      http.MethodGet,
		Path:        taskPath + "/guests",
		Summary:     "List pending guest invitations sent for a task",
		Description: "Expired invitations are included (expires_at in the past) so that they can be resent." +
			manageDoc,
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, h.SentInvitations)

	huma.Register(api, huma.Operation{
		OperationID: "set-task-guest-role",
		Method:      http.MethodPut,
		Path:        taskPath + "/guests/{userId}",
		Summary:     "Change a guest's role on a task",
		Description: "Changes the role ('view' or 'edit') of a guest who accepted an invitation on this task." +
			manageDoc,
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, h.SetRole)

	huma.Register(api, huma.Operation{
		OperationID: "remove-task-guest",
		Method:      http.MethodDelete,
		Path:        taskPath + "/guests/{userId}",
		Summary:     "Remove a guest from a task",
		Description: "Removes the access of a guest who accepted an invitation on this task; they no longer see " +
			"it nor appear among its assignees." + manageDoc,
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Remove)

	huma.Register(api, huma.Operation{
		OperationID: "list-received-task-guest-invitations",
		Method:      http.MethodGet,
		Path:        "/guest-invitations/received",
		Summary:     "List task guest invitations received by the current user",
		Description: "Returns the pending invitations that have not expired.",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound},
	}, h.ReceivedInvitations)

	huma.Register(api, huma.Operation{
		OperationID: "update-task-guest-invitation",
		Method:      http.MethodPatch,
		Path:        "/guest-invitations/{id}",
		Summary:     "Accept or decline a task guest invitation",
		Description: "Once accepted, the guest sees the task and appears among its assignees. An expired " +
			"invitation can no longer be accepted (410); its author may resend it. Only pending invitations can " +
			"be answered (404 otherwise). 409 if the caller is already a guest of the task, or has joined the " +
			"task's organisation since the invitation was sent.",
		Tags:   tags,
		Errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusGone},
	}, h.UpdateInvitationStatus)

	huma.Register(api, huma.Operation{
		OperationID: "resend-task-guest-invitation",
		Method:      http.MethodPost,
		Path:        "/guest-invitations/{id}/resend",
		Summary:     "Resend a task guest invitation",
		Description: "Sends the invitation email again and gives the invitation 7 more days from now, expired or " +
			"not. Allowed for the author of the invitation only, as long as they may still invite guests on " +
			"the workspace.",
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Resend)
}
