package handler

import (
	"context"
	"errors"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/models"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"
	"kanbano-api/internal/storage"
	"kanbano-api/internal/ws"
	"log/slog"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type WorkspaceHandler struct {
	repo         *repository.WorkspaceRepository
	role         *repository.RoleRepository
	organisation *repository.OrganisationRepository
	store        *storage.Client
	hub          *ws.Hub
	billing      *BillingHandler
}

func NewWorkspaceHandler(repo *repository.WorkspaceRepository, role *repository.RoleRepository, organisation *repository.OrganisationRepository, store *storage.Client, hub *ws.Hub, billing *BillingHandler) *WorkspaceHandler {
	return &WorkspaceHandler{repo: repo, role: role, organisation: organisation, store: store, hub: hub, billing: billing}
}

func (h *WorkspaceHandler) resolveAssigneeAvatars(detail *models.WorkspaceDetail) {
	for m := range detail.Members {
		detail.Members[m].Avatar = avatarSet(h.store, detail.Members[m].ID, detail.Members[m].AvatarVersion)
	}
	for c := range detail.Columns {
		for t := range detail.Columns[c].Tasks {
			users := detail.Columns[c].Tasks[t].AssignedUsers
			for u := range users {
				users[u].Avatar = avatarSet(h.store, users[u].ID, users[u].AvatarVersion)
			}
		}
	}
}

type ListWorkspacesInput struct {
	Q    string `query:"q" doc:"Search query. When set, returns []WorkspaceSearchResult regardless of other params."`
	View string `query:"view" enum:"names,recent" doc:"'names' returns []WorkspaceName, 'recent' returns []Workspace unpaginated. Ignored if q is set."`
	PaginationInput
}

// ListWorkspacesOutput holds a []models.WorkspaceSearchResult, a
// []models.WorkspaceName or a []models.Workspace depending on the query.
type ListWorkspacesOutput struct {
	Body any
}

func (h *WorkspaceHandler) List(ctx context.Context, in *ListWorkspacesInput) (*ListWorkspacesOutput, error) {
	userID := userIDFromContext(ctx)

	var (
		workspaces any
		err        error
	)
	switch q := strings.TrimSpace(in.Q); {
	case q != "":
		if strings.ContainsRune(q, 0) {
			return nil, badRequestError(ctx, "invalid q")
		}
		workspaces, err = h.repo.Search(ctx, userID, q)
	case in.View == "names":
		workspaces, err = h.repo.ListNames(ctx, userID)
	case in.View == "recent":
		workspaces, err = h.repo.ListRecent(ctx, userID)
	default:
		workspaces, err = h.repo.List(ctx, userID, in.Limit, in.Offset)
	}
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return &ListWorkspacesOutput{Body: workspaces}, nil
}

func (h *WorkspaceHandler) recentOrNil(ctx context.Context, userID uuid.UUID) any {
	recent, err := h.repo.ListRecent(ctx, userID)
	if err != nil {
		logging.Logger.Error("failed to load recent workspaces for broadcast", slog.Any("error", err))
		return nil
	}
	return recent
}

type CreateWorkspaceInput struct {
	Body struct {
		Name        string  `json:"name" minLength:"1" maxLength:"100"`
		Description *string `json:"description,omitempty" maxLength:"2000"`
	}
}

func (h *WorkspaceHandler) Create(ctx context.Context, in *CreateWorkspaceInput) (*CreatedOutput, error) {
	userID := userIDFromContext(ctx)

	organisationID, err := h.organisation.OwnedID(ctx, userID)
	orgRole := permissions.Owner
	if errors.Is(err, pgx.ErrNoRows) {
		orgRole = ""
	} else if err != nil {
		return nil, internalError(ctx, err)
	}
	if err := requirePermission(ctx, permissions.CanCreateWorkspace(orgRole), errOwnerRequired); err != nil {
		return nil, err
	}
	if err := h.billing.requireWorkspaceSlot(ctx, userID, organisationID); err != nil {
		return nil, err
	}

	workspace, err := h.repo.Create(ctx, organisationID, in.Body.Name, in.Body.Description, userID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	h.hub.Broadcast(userID, ws.Event{
		Type:        ws.WorkspaceCreated,
		WorkspaceID: &workspace.ID,
		Data:        workspace,
		Recent:      h.recentOrNil(ctx, userID),
	})
	return created(workspace.ID), nil
}

type GetWorkspaceInput struct {
	WorkspacePath
}

func (h *WorkspaceHandler) Get(ctx context.Context, in *GetWorkspaceInput) (*JSONOutput[models.WorkspaceDetail], error) {
	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	detail, err := h.repo.GetByID(ctx, in.ID, userIDFromContext(ctx), !permissions.CanViewWorkspace(access))
	if err != nil {
		return nil, repoError(ctx, err, "workspace not found")
	}
	h.resolveAssigneeAvatars(&detail)

	return jsonBody(detail), nil
}

type UpdateWorkspaceInput struct {
	WorkspacePath
	Body struct {
		Name        *string                       `json:"name,omitempty" minLength:"1" maxLength:"100"`
		Description *string                       `json:"description,omitempty" maxLength:"2000"`
		Members     []UpdateWorkspaceMemberAccess `json:"members,omitempty" doc:"Access to change, at most one entry per member"`
	}
}

type UpdateWorkspaceMemberAccess struct {
	ID         uuid.UUID `json:"id"`
	Visibility *string   `json:"visibility,omitempty" enum:"private,public"`
	Role       *string   `json:"role,omitempty" enum:"view,edit"`
}

// Resolve refuses a member listed twice.
func (in *UpdateWorkspaceInput) Resolve(huma.Context) []error {
	seen := make(map[uuid.UUID]bool, len(in.Body.Members))
	for i, m := range in.Body.Members {
		if seen[m.ID] {
			return []error{&huma.ErrorDetail{
				Message:  "duplicate member",
				Location: "body.members[" + strconv.Itoa(i) + "].id",
				Value:    m.ID,
			}}
		}
		seen[m.ID] = true
	}
	return nil
}

func (h *WorkspaceHandler) Update(ctx context.Context, in *UpdateWorkspaceInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)

	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanEditWorkspace(access), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	members := make([]repository.WorkspaceMemberAccess, len(in.Body.Members))
	for i, m := range in.Body.Members {
		members[i] = repository.WorkspaceMemberAccess{MemberID: m.ID, Visibility: m.Visibility, Role: m.Role}
	}
	if err := requireMembersAccessChange(ctx, h.role, in.ID, userID, access, members); err != nil {
		return nil, err
	}

	workspace, err := h.repo.Update(ctx, in.ID, userID, in.Body.Name, in.Body.Description, members)
	if err != nil {
		return nil, repoError(ctx, err, "workspace not found")
	}

	h.hub.Broadcast(userID, ws.Event{Type: ws.WorkspaceUpdated, WorkspaceID: &workspace.ID, Data: workspace})
	return updated(), nil
}

type DeleteWorkspaceInput struct {
	WorkspacePath
}

func (h *WorkspaceHandler) Delete(ctx context.Context, in *DeleteWorkspaceInput) (*struct{}, error) {
	userID := userIDFromContext(ctx)

	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanDeleteWorkspace(access), errOwnerRequired); err != nil {
		return nil, err
	}

	workspace, err := h.repo.SoftDelete(ctx, in.ID, userID)
	if err != nil {
		return nil, repoError(ctx, err, "workspace not found")
	}

	h.hub.Broadcast(userID, ws.Event{
		Type:        ws.WorkspaceDeleted,
		WorkspaceID: &workspace.ID,
	})
	return nil, nil
}

// requireMembersAccessChange checks that the caller may change the access
// of every listed member: each one belongs to the workspace's organisation
// (404 otherwise), is not the caller, and is a user the caller may manage
// (permissions.CanManageWorkspaceAccess), 403 otherwise.
func requireMembersAccessChange(ctx context.Context, roleRepo *repository.RoleRepository, workspaceID, userID uuid.UUID, access permissions.Access, members []repository.WorkspaceMemberAccess) error {
	if len(members) == 0 {
		return nil
	}

	memberIDs := make([]uuid.UUID, len(members))
	for i, m := range members {
		memberIDs[i] = m.MemberID
	}
	orgRoles, err := roleRepo.OrgRoles(ctx, workspaceID, memberIDs)
	if err != nil {
		return internalError(ctx, err)
	}

	for _, m := range members {
		orgRole, found := orgRoles[m.MemberID]
		switch {
		case !found:
			return notFoundError(ctx, "member not found in this organisation")
		case m.MemberID == userID:
			return forbiddenError(ctx, "cannot change your own access")
		case !permissions.CanManageWorkspaceAccess(access, orgRole):
			return forbiddenError(ctx, "cannot manage this member's access")
		}
	}
	return nil
}
