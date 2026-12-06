package handler

import (
	"context"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/models"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"
	"kanbano-api/internal/storage"
	"kanbano-api/internal/ws"
	"log/slog"
	"strings"

	"github.com/google/uuid"
)

type TaskHandler struct {
	repo         *repository.TaskRepository
	columnRepo   *repository.ColumnRepository
	tagRepo      *repository.TagRepository
	role         *repository.RoleRepository
	taskAssignee *repository.TaskAssigneeRepository
	store        *storage.Client
	hub          *ws.Hub
}

type TaskHandlerDeps struct {
	Repo         *repository.TaskRepository
	ColumnRepo   *repository.ColumnRepository
	TagRepo      *repository.TagRepository
	Role         *repository.RoleRepository
	TaskAssignee *repository.TaskAssigneeRepository
	Store        *storage.Client
	Hub          *ws.Hub
}

// errGuestDescriptionOnly is the 403 of a guest with 'edit' who changes
// anything but the description of their task.
const errGuestDescriptionOnly = "guests can only edit the description"

var validTaskStatuses = map[string]bool{
	"À faire":  true,
	"En cours": true,
	"Terminé":  true,
}

func validateStatus(ctx context.Context, status *string) error {
	if status == nil || *status == "" || validTaskStatuses[*status] {
		return nil
	}
	return unprocessableError(ctx, "invalid status")
}

func NewTaskHandler(deps TaskHandlerDeps) *TaskHandler {
	return &TaskHandler{
		repo:         deps.Repo,
		columnRepo:   deps.ColumnRepo,
		tagRepo:      deps.TagRepo,
		role:         deps.Role,
		taskAssignee: deps.TaskAssignee,
		store:        deps.Store,
		hub:          deps.Hub,
	}
}

func (h *TaskHandler) resolveTagID(ctx context.Context, userID uuid.UUID, tagID *uuid.UUID, tagName *string) (*uuid.UUID, error) {
	if tagID != nil {
		exists, err := h.tagRepo.Exists(ctx, *tagID, userID)
		if err != nil {
			return nil, internalError(ctx, err)
		}
		if !exists {
			return nil, notFoundError(ctx, "tag not found")
		}
		return tagID, nil
	}

	if tagName != nil && strings.TrimSpace(*tagName) != "" {
		tag, err := h.tagRepo.GetOrCreate(ctx, userID, *tagName)
		if err != nil {
			return nil, internalError(ctx, err)
		}
		return &tag.ID, nil
	}

	return nil, nil
}

func (h *TaskHandler) broadcastTask(ctx context.Context, userID, workspaceID uuid.UUID, eventType ws.EventType, task models.Task) {
	taskWithTag := models.TaskWithTag{
		ID:            task.ID,
		Name:          task.Name,
		Description:   task.Description,
		Position:      task.Position,
		ColumnID:      task.ColumnID,
		TagID:         task.TagID,
		Status:        task.Status,
		CreatedBy:     task.CreatedBy,
		CreatedAt:     task.CreatedAt,
		UpdatedAt:     task.UpdatedAt,
		AssignedUsers: []models.TaskAssignedUser{},
	}
	if task.TagID != nil {
		tag, err := h.tagRepo.GetByID(ctx, *task.TagID)
		if err != nil {
			logging.Logger.Error("failed to load tag for task broadcast", slog.Any("error", err))
		} else {
			taskWithTag.Tag = &tag
		}
	}

	assignees, err := h.taskAssignee.ListForTask(ctx, task.ID)
	if err != nil {
		logging.Logger.Error("failed to load assignees for task broadcast", slog.Any("error", err))
	} else {
		taskWithTag.AssignedUsers = make([]models.TaskAssignedUser, len(assignees))
		for i, a := range assignees {
			taskWithTag.AssignedUsers[i] = models.TaskAssignedUser{
				ID:     a.ID,
				Email:  a.Email,
				Avatar: avatarSet(h.store, a.ID, a.AvatarVersion),
			}
		}
	}

	h.hub.Broadcast(userID, ws.Event{Type: eventType, WorkspaceID: &workspaceID, Data: taskWithTag})
}

// requireColumn resolves the workspace like requireWorkspace (including the
// guest role on taskID unless it is uuid.Nil), then checks that the column
// belongs to it.
func requireColumn(ctx context.Context, roleRepo *repository.RoleRepository, columnRepo *repository.ColumnRepository, in ColumnPath, taskID uuid.UUID) (permissions.Access, error) {
	access, err := requireWorkspace(ctx, roleRepo, in.ID, taskID)
	if err != nil {
		return access, err
	}

	colExists, err := columnRepo.Exists(ctx, in.ColumnID, in.ID)
	if err != nil {
		return access, internalError(ctx, err)
	}
	if !colExists {
		return access, notFoundError(ctx, "column not found")
	}
	return access, nil
}

// requireTaskInColumn checks that the task exists in the column. Answers a
// 404 otherwise.
func requireTaskInColumn(ctx context.Context, taskRepo *repository.TaskRepository, in TaskPath) error {
	exists, err := taskRepo.Exists(ctx, in.TaskID, in.ColumnID)
	if err != nil {
		return internalError(ctx, err)
	}
	if !exists {
		return notFoundError(ctx, "task not found")
	}
	return nil
}

// requireTaskAccess checks that the caller sees the task: every task for a
// member with access to the workspace, only the tasks shared with them for
// a guest. Answers a 404 otherwise.
func requireTaskAccess(ctx context.Context, access permissions.Access) error {
	if !permissions.CanViewTask(access) {
		return notFoundError(ctx, "task not found")
	}
	return nil
}

type CreateTaskInput struct {
	ColumnPath
	Body struct {
		Name        string     `json:"name" minLength:"1" maxLength:"200"`
		Description *string    `json:"description,omitempty" maxLength:"5000"`
		TagID       *uuid.UUID `json:"tag_id,omitempty"`
		TagName     *string    `json:"tag_name,omitempty" maxLength:"50"`
		Status      *string    `json:"status,omitempty" doc:"'À faire', 'En cours' or 'Terminé'; an empty string is ignored"`
	}
}

func (h *TaskHandler) Create(ctx context.Context, in *CreateTaskInput) (*CreatedOutput, error) {
	userID := userIDFromContext(ctx)

	access, err := requireColumn(ctx, h.role, h.columnRepo, in.ColumnPath, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanCreateOrDeleteContent(access), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	if err := validateStatus(ctx, in.Body.Status); err != nil {
		return nil, err
	}

	tagID, err := h.resolveTagID(ctx, userID, in.Body.TagID, in.Body.TagName)
	if err != nil {
		return nil, err
	}

	task, err := h.repo.Create(ctx, in.Body.Name, in.Body.Description, in.ColumnID, tagID, in.Body.Status, userID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	h.broadcastTask(ctx, userID, in.ID, ws.TaskCreated, task)
	return created(task.ID), nil
}

type UpdateTaskInput struct {
	TaskPath
	Body struct {
		Name           *string    `json:"name,omitempty" minLength:"1" maxLength:"200"`
		Description    *string    `json:"description,omitempty" maxLength:"5000"`
		TagID          *uuid.UUID `json:"tag_id,omitempty"`
		TagName        *string    `json:"tag_name,omitempty" maxLength:"50"`
		Status         *string    `json:"status,omitempty" doc:"'À faire', 'En cours' or 'Terminé'; an empty string is ignored"`
		Position       *int       `json:"position,omitempty" minimum:"0" maximum:"2147483647" doc:"Moves the task; the order chosen is kept, only a new or modified task goes first"`
		TargetColumnID *uuid.UUID `json:"targetColumnId,omitempty" doc:"Moves the task to this column, at position (last when absent)"`
	}
}

func (h *TaskHandler) Update(ctx context.Context, in *UpdateTaskInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)
	body := in.Body

	if err := h.checkUpdate(ctx, in); err != nil {
		return nil, err
	}

	tagID, err := h.resolveTagID(ctx, userID, body.TagID, body.TagName)
	if err != nil {
		return nil, err
	}

	task, err := h.repo.Update(ctx, repository.TaskUpdate{
		ID:          in.TaskID,
		ColumnID:    in.ColumnID,
		Name:        body.Name,
		Description: body.Description,
		TagID:       tagID,
		Status:      body.Status,
		ActorID:     userID,
	})
	if err != nil {
		return nil, repoError(ctx, err, "task not found")
	}

	if body.Position != nil || body.TargetColumnID != nil {
		task, err = h.repo.Reorder(ctx, in.TaskID, in.ColumnID, body.Position, body.TargetColumnID, userID)
		if err != nil {
			return nil, repoError(ctx, err, "task not found")
		}
	}

	h.broadcastTask(ctx, userID, in.ID, ws.TaskUpdated, task)
	return updated(), nil
}

// checkUpdate checks that the caller may apply the update and that its body
// is valid: a guest with edit access may only change the description, and a
// move must target a column of the same workspace.
func (h *TaskHandler) checkUpdate(ctx context.Context, in *UpdateTaskInput) error {
	body := in.Body

	access, err := requireColumn(ctx, h.role, h.columnRepo, in.ColumnPath, in.TaskID)
	if err != nil {
		return err
	}

	if err := requireTaskAccess(ctx, access); err != nil {
		return err
	}
	if err := requirePermission(ctx, permissions.CanEditTaskDescription(access), errEditAccessRequired); err != nil {
		return err
	}

	onlyDescription := body.Name == nil && body.TagID == nil && body.TagName == nil && body.Status == nil &&
		body.Position == nil && body.TargetColumnID == nil
	if err := requirePermission(ctx, permissions.CanEditContent(access) || onlyDescription, errGuestDescriptionOnly); err != nil {
		return err
	}

	if err := validateStatus(ctx, body.Status); err != nil {
		return err
	}

	if body.TargetColumnID != nil {
		return h.requireTargetColumn(ctx, in.ID, *body.TargetColumnID)
	}
	return nil
}

// requireTargetColumn checks that the destination column of a move exists
// in the workspace. Answers a 404 otherwise.
func (h *TaskHandler) requireTargetColumn(ctx context.Context, workspaceID, targetColumnID uuid.UUID) error {
	colExists, err := h.columnRepo.Exists(ctx, targetColumnID, workspaceID)
	if err != nil {
		return internalError(ctx, err)
	}
	if !colExists {
		return notFoundError(ctx, "target column not found in this workspace")
	}
	return nil
}

type DeleteTaskInput struct {
	TaskPath
}

func (h *TaskHandler) Delete(ctx context.Context, in *DeleteTaskInput) (*struct{}, error) {
	userID := userIDFromContext(ctx)

	access, err := requireColumn(ctx, h.role, h.columnRepo, in.ColumnPath, in.TaskID)
	if err != nil {
		return nil, err
	}

	if err := requireTaskAccess(ctx, access); err != nil {
		return nil, err
	}
	if err := requirePermission(ctx, permissions.CanCreateOrDeleteContent(access), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	task, err := h.repo.SoftDelete(ctx, in.TaskID, in.ColumnID, userID)
	if err != nil {
		return nil, repoError(ctx, err, "task not found")
	}

	h.broadcastTask(ctx, userID, in.ID, ws.TaskDeleted, task)
	return nil, nil
}

// requireTask resolves the task like requireColumn, then checks that it
// exists in the column and that the caller sees it.
func (h *TaskHandler) requireTask(ctx context.Context, in TaskPath) (permissions.Access, error) {
	access, err := requireColumn(ctx, h.role, h.columnRepo, in.ColumnPath, in.TaskID)
	if err != nil {
		return access, err
	}
	if err := requireTaskInColumn(ctx, h.repo, in); err != nil {
		return access, err
	}
	return access, requireTaskAccess(ctx, access)
}

type TaskAssigneesInput struct {
	TaskPath
}

func (h *TaskHandler) Assignees(ctx context.Context, in *TaskAssigneesInput) (*ListOutput[models.TaskAssignee], error) {
	if _, err := h.requireTask(ctx, in.TaskPath); err != nil {
		return nil, err
	}

	assignees, err := h.taskAssignee.ListForTask(ctx, in.TaskID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(assignees), nil
}

type AssignTaskInput struct {
	TaskPath
	Body struct {
		MemberID uuid.UUID `json:"member_id"`
	}
}

func (h *TaskHandler) Assign(ctx context.Context, in *AssignTaskInput) (*struct{}, error) {
	access, err := h.requireTask(ctx, in.TaskPath)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanAssign(access), errEditAccessRequired); err != nil {
		return nil, err
	}

	memberAccess, err := h.role.ResolveAccess(ctx, in.ID, uuid.Nil, in.Body.MemberID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	if !permissions.CanViewWorkspace(memberAccess) {
		return nil, notFoundError(ctx, "member not found in this workspace")
	}

	if err := h.taskAssignee.Assign(ctx, in.TaskID, in.Body.MemberID, userIDFromContext(ctx)); err != nil {
		return nil, internalError(ctx, err)
	}
	return nil, nil
}

type UnassignTaskInput struct {
	TaskPath
	MemberID uuid.UUID `path:"memberId" doc:"Member ID"`
}

func (h *TaskHandler) Unassign(ctx context.Context, in *UnassignTaskInput) (*struct{}, error) {
	access, err := h.requireTask(ctx, in.TaskPath)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanAssign(access), errEditAccessRequired); err != nil {
		return nil, err
	}

	if err := h.taskAssignee.Unassign(ctx, in.TaskID, in.MemberID); err != nil {
		return nil, internalError(ctx, err)
	}
	return nil, nil
}

type TaskRolesInput struct {
	WorkspacePath
}

func (h *TaskHandler) Roles(ctx context.Context, in *TaskRolesInput) (*ListOutput[models.TaskRole], error) {
	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	roles, err := h.role.ListTaskRoles(ctx, in.ID, userIDFromContext(ctx), access)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(roles), nil
}
