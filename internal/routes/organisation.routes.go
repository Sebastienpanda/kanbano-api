package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func OrganisationRoutes(api huma.API, h *handler.OrganisationHandler) {
	tags := []string{"organisation"}
	ownerOnly := "Allowed for the organisation owner only."

	huma.Register(api, huma.Operation{
		OperationID: "list-organisations",
		Method:      http.MethodGet,
		Path:        "/organisations",
		Summary:     "List the caller's organisations",
		Description: "Returns the organisations the caller owns (first, at most one) or belongs to as admin or " +
			"member, with their role in each.",
		Tags: tags,
	}, h.List)

	huma.Register(api, huma.Operation{
		OperationID: "get-organisation",
		Method:      http.MethodGet,
		Path:        "/organisations/{orgId}",
		Summary:     "Get an organisation",
		Description: "Returns the organisation, the caller's role in it and its members, the owner first. " +
			"Visible to every person of the organisation.",
		Tags:   tags,
		Errors: []int{http.StatusNotFound},
	}, h.Get)

	huma.Register(api, huma.Operation{
		OperationID: "update-organisation",
		Method:      http.MethodPatch,
		Path:        "/organisations/{orgId}",
		Summary:     "Rename an organisation",
		Description: ownerOnly,
		Tags:        tags,
		Errors:      []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Update)

	huma.Register(api, huma.Operation{
		OperationID: "delete-organisation",
		Method:      http.MethodDelete,
		Path:        "/organisations/{orgId}",
		Summary:     "Delete an organisation",
		Description: "Soft-deletes the organisation with all its workspaces, columns and tasks: nobody sees them " +
			"anymore. The owner does not get a new organisation, so they can no longer create workspaces. " +
			ownerOnly,
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.Delete)

	huma.Register(api, huma.Operation{
		OperationID: "invite-organisation-member",
		Method:      http.MethodPost,
		Path:        "/organisations/{orgId}/invitations",
		Summary:     "Invite someone into an organisation",
		Description: "Sends an organisation-level invitation by email. role is the organisation role granted on " +
			"acceptance ('member' by default, or 'admin'). If the invitee is a guest on tasks of the " +
			"organisation, accepting turns those guest accesses into access to the tasks' workspaces. " +
			ownerOnly,
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
	}, h.Invite)

	huma.Register(api, huma.Operation{
		OperationID: "list-sent-organisation-invitations",
		Method:      http.MethodGet,
		Path:        "/organisations/{orgId}/invitations",
		Summary:     "List the pending invitations of an organisation",
		Description: ownerOnly,
		Tags:        tags,
		Errors:      []int{http.StatusForbidden, http.StatusNotFound},
	}, h.SentInvitations)

	huma.Register(api, huma.Operation{
		OperationID: "set-organisation-member-role",
		Method:      http.MethodPatch,
		Path:        "/organisations/{orgId}/members/{memberId}",
		Summary:     "Change a member's organisation role",
		Description: "Switches a member between 'admin' and 'member'. Allowed for the organisation owner only, " +
			"who cannot change their own role.",
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, h.SetMemberRole)

	huma.Register(api, huma.Operation{
		OperationID: "remove-organisation-member",
		Method:      http.MethodDelete,
		Path:        "/organisations/{orgId}/members/{memberId}",
		Summary:     "Remove a member from an organisation",
		Description: "Removes an admin or member from the organisation, along with their access to its " +
			"workspaces and their assignments on its tasks. Allowed for the organisation owner only, who cannot " +
			"remove themselves.",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusForbidden, http.StatusNotFound},
	}, h.RemoveMember)

	huma.Register(api, huma.Operation{
		OperationID: "get-organisation-member-profile",
		Method:      http.MethodGet,
		Path:        "/organisations/{orgId}/members/{memberId}/profile",
		Summary:     "Get a member's profile within an organisation",
		Description: "Returns the person's identity, organisation role ('owner', 'admin' or 'member') and, for " +
			"each workspace, whether it is shared with them (visibility 'public', 'private' otherwise) and their " +
			"role there ('view' by default, 'edit'). The owner gets every workspace of the organisation, an " +
			"admin only the workspaces shared with them. Allowed for the owner and admins.",
		Tags:   tags,
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, h.MemberProfile)

	huma.Register(api, huma.Operation{
		OperationID: "list-received-organisation-invitations",
		Method:      http.MethodGet,
		Path:        "/organisation-invitations/received",
		Summary:     "List organisation invitations received by the current user",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound},
	}, h.ReceivedInvitations)

	huma.Register(api, huma.Operation{
		OperationID: "update-organisation-invitation",
		Method:      http.MethodPatch,
		Path:        "/organisation-invitations/{id}",
		Summary:     "Accept or decline an organisation invitation",
		Description: "Accepting makes the caller an admin or member of the organisation. Their guest accesses on " +
			"tasks of that organisation are removed and replaced by access to the tasks' workspaces, with the " +
			"guest role ('edit' if they had it on at least one task of the workspace).",
		Tags:   tags,
		Errors: []int{http.StatusNotFound},
	}, h.UpdateInvitationStatus)
}
