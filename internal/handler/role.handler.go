package handler

import (
	"context"
	"kanbano-api/internal/models"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"

	"github.com/google/uuid"
)

type RoleHandler struct {
	role         *repository.RoleRepository
	organisation *repository.OrganisationRepository
	workspace    *repository.WorkspaceRepository
}

func NewRoleHandler(role *repository.RoleRepository, organisation *repository.OrganisationRepository, workspace *repository.WorkspaceRepository) *RoleHandler {
	return &RoleHandler{role: role, organisation: organisation, workspace: workspace}
}

type RoleInput struct {
	OrganisationID uuid.UUID `query:"organisation_id" doc:"Organisation ID (ignored when workspace_id is set)"`
	WorkspaceID    uuid.UUID `query:"workspace_id" doc:"Workspace ID"`
	TaskID         uuid.UUID `query:"task_id" doc:"Task ID (requires workspace_id)"`
}

type RoleResponse struct {
	Role string `json:"role" enum:"owner,admin,member,view,edit"`
}

func (h *RoleHandler) Role(ctx context.Context, in *RoleInput) (*JSONOutput[RoleResponse], error) {
	userID := userIDFromContext(ctx)

	if in.WorkspaceID == uuid.Nil {
		return h.organisationRole(ctx, userID, in.OrganisationID)
	}

	access, err := h.role.ResolveAccess(ctx, in.WorkspaceID, in.TaskID, userID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	if !permissions.CanSeeWorkspace(access) {
		return nil, forbiddenError(ctx, "no access to this workspace")
	}

	if in.TaskID != uuid.Nil {
		inWorkspace, err := h.role.TaskInWorkspace(ctx, in.TaskID, in.WorkspaceID)
		if err != nil {
			return nil, internalError(ctx, err)
		}
		if !inWorkspace {
			return nil, forbiddenError(ctx, "no access to this task")
		}
	}

	role := permissions.View
	switch {
	case in.TaskID != uuid.Nil && !permissions.CanViewTask(access):
		return nil, forbiddenError(ctx, "no access to this task")
	case permissions.CanEditContent(access), in.TaskID != uuid.Nil && access.GuestRole == permissions.Edit:
		role = permissions.Edit
	}

	return jsonBody(RoleResponse{Role: role}), nil
}

// organisationRole answers GET /roles?organisation_id=...
func (h *RoleHandler) organisationRole(ctx context.Context, userID, organisationID uuid.UUID) (*JSONOutput[RoleResponse], error) {
	if organisationID == uuid.Nil {
		return nil, badRequestError(ctx, "organisation_id or workspace_id required")
	}

	role, err := h.organisation.GetRole(ctx, organisationID, userID)
	if err != nil {
		return nil, repoError(ctx, err, "organisation not found")
	}
	return jsonBody(RoleResponse{Role: role}), nil
}

type AbilitiesInput struct {
	WorkspacePath
}

func (h *RoleHandler) Abilities(ctx context.Context, in *AbilitiesInput) (*ListOutput[models.AbilityRule], error) {
	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	rules, err := h.role.BuildWorkspaceAbilities(ctx, in.ID, userIDFromContext(ctx), access)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(rules), nil
}

type SetWorkspaceRoleInput struct {
	WorkspacePath
	MemberID uuid.UUID `path:"memberID" doc:"Member ID (user ID)"`
	Body     struct {
		Visibility *string `json:"visibility,omitempty" enum:"private,public"`
		Role       *string `json:"role,omitempty" enum:"view,edit"`
	}
}

func (h *RoleHandler) SetWorkspaceRole(ctx context.Context, in *SetWorkspaceRoleInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)

	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanEditWorkspace(access), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	members := []repository.WorkspaceMemberAccess{{MemberID: in.MemberID, Visibility: in.Body.Visibility, Role: in.Body.Role}}
	if err := requireMembersAccessChange(ctx, h.role, in.ID, userID, access, members); err != nil {
		return nil, err
	}

	if _, err := h.workspace.Update(ctx, in.ID, userID, nil, nil, members); err != nil {
		return nil, repoError(ctx, err, "workspace not found")
	}
	return updated(), nil
}
