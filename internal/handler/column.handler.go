package handler

import (
	"context"
	"kanbano-api/internal/models"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"
	"kanbano-api/internal/ws"

	"github.com/google/uuid"
)

type ColumnHandler struct {
	repo *repository.ColumnRepository
	role *repository.RoleRepository
	hub  *ws.Hub
}

func NewColumnHandler(repo *repository.ColumnRepository, role *repository.RoleRepository, hub *ws.Hub) *ColumnHandler {
	return &ColumnHandler{repo: repo, role: role, hub: hub}
}

type ColumnNamesInput struct {
	WorkspacePath
}

func (h *ColumnHandler) Names(ctx context.Context, in *ColumnNamesInput) (*ListOutput[models.ColumnName], error) {
	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanViewWorkspace(access), errGuestLimitedToTasks); err != nil {
		return nil, err
	}

	names, err := h.repo.ListNames(ctx, in.ID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(names), nil
}

func (h *ColumnHandler) broadcastColumn(userID, workspaceID uuid.UUID, eventType ws.EventType, column models.Column) {
	h.hub.Broadcast(userID, ws.Event{Type: eventType, WorkspaceID: &workspaceID, Data: column})
}

type CreateColumnInput struct {
	WorkspacePath
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"100"`
	}
}

func (h *ColumnHandler) Create(ctx context.Context, in *CreateColumnInput) (*CreatedOutput, error) {
	userID := userIDFromContext(ctx)

	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanCreateOrDeleteContent(access), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	column, err := h.repo.Create(ctx, in.Body.Name, in.ID, userID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	h.broadcastColumn(userID, in.ID, ws.ColumnCreated, column)
	return created(column.ID), nil
}

type UpdateColumnInput struct {
	ColumnPath
	Body struct {
		Name     *string `json:"name,omitempty" minLength:"1" maxLength:"100"`
		Position *int    `json:"position,omitempty" minimum:"0" maximum:"2147483647"`
	}
}

func (h *ColumnHandler) Update(ctx context.Context, in *UpdateColumnInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)

	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanEditContent(access), errEditAccessRequired); err != nil {
		return nil, err
	}

	column, err := h.repo.Update(ctx, in.ColumnID, in.ID, in.Body.Name, userID)
	if err != nil {
		return nil, repoError(ctx, err, "column not found")
	}

	if in.Body.Position != nil {
		column, err = h.repo.Reorder(ctx, in.ColumnID, in.ID, *in.Body.Position, userID)
		if err != nil {
			return nil, repoError(ctx, err, "column not found")
		}
	}

	h.broadcastColumn(userID, in.ID, ws.ColumnUpdated, column)
	return updated(), nil
}

type DeleteColumnInput struct {
	ColumnPath
}

func (h *ColumnHandler) Delete(ctx context.Context, in *DeleteColumnInput) (*struct{}, error) {
	userID := userIDFromContext(ctx)

	access, err := requireWorkspace(ctx, h.role, in.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanCreateOrDeleteContent(access), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	column, err := h.repo.SoftDelete(ctx, in.ColumnID, in.ID, userID)
	if err != nil {
		return nil, repoError(ctx, err, "column not found")
	}

	h.broadcastColumn(userID, in.ID, ws.ColumnDeleted, column)
	return nil, nil
}
