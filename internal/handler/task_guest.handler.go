package handler

import (
	"context"
	"errors"
	"kanbano-api/internal/brevo"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/models"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// TaskGuestHandler manages invitations for external guests scoped to a
// single task — people with no organisation membership at all. It is
// deliberately separate from TaskHandler.Assign/Assignees, which manage
// task_assignees for existing organisation members.
type TaskGuestHandler struct {
	repo            *repository.TaskGuestRepository
	columnRepo      *repository.ColumnRepository
	taskRepo        *repository.TaskRepository
	userRepo        *repository.UserRepository
	role            *repository.RoleRepository
	mailer          *brevo.Client
	invitationTplID int
	frontendBaseURL string
	billing         *BillingHandler
}

type TaskGuestHandlerConfig struct {
	Repo            *repository.TaskGuestRepository
	ColumnRepo      *repository.ColumnRepository
	TaskRepo        *repository.TaskRepository
	UserRepo        *repository.UserRepository
	Role            *repository.RoleRepository
	Mailer          *brevo.Client
	InvitationTplID int
	FrontendBaseURL string
	Billing         *BillingHandler
}

func NewTaskGuestHandler(cfg TaskGuestHandlerConfig) *TaskGuestHandler {
	return &TaskGuestHandler{
		repo:            cfg.Repo,
		columnRepo:      cfg.ColumnRepo,
		taskRepo:        cfg.TaskRepo,
		userRepo:        cfg.UserRepo,
		role:            cfg.Role,
		mailer:          cfg.Mailer,
		invitationTplID: cfg.InvitationTplID,
		frontendBaseURL: cfg.FrontendBaseURL,
		billing:         cfg.Billing,
	}
}

type InviteTaskGuestInput struct {
	TaskPath
	Body struct {
		Email string  `json:"email" format:"email"`
		Role  *string `json:"role,omitempty" enum:"view,edit" doc:"Guest role on the task, 'view' by default"`
	}
}

func (h *TaskGuestHandler) Invite(ctx context.Context, in *InviteTaskGuestInput) (*CreatedOutput, error) {
	userID := userIDFromContext(ctx)

	access, err := h.requireGuestManagement(ctx, in.TaskPath)
	if err != nil {
		return nil, err
	}
	if err := h.billing.requireGuestSlot(ctx, access, in.ID, in.Body.Email); err != nil {
		return nil, err
	}

	guest, err := h.repo.CreateInvitation(ctx, repository.TaskGuestInvitationParams{
		TaskID:    in.TaskID,
		Email:     in.Body.Email,
		InvitedBy: userID,
		Role:      in.Body.Role,
	})
	switch {
	case errors.Is(err, repository.ErrTaskGuestInvitationAlreadyPending):
		return nil, conflictError(ctx, "an invitation is already pending for this email")
	case errors.Is(err, repository.ErrTaskGuestAlreadyHasAccess):
		return nil, conflictError(ctx, "this user already has access to this task")
	case err != nil:
		return nil, internalError(ctx, err)
	}

	h.notifyGuest(ctx, guest, userID)

	return created(guest.ID), nil
}

// requireGuestManagement checks that the task exists in the column of the
// workspace and that the caller may manage its guests.
func (h *TaskGuestHandler) requireGuestManagement(ctx context.Context, in TaskPath) (permissions.Access, error) {
	access, err := requireColumn(ctx, h.role, h.columnRepo, in.ColumnPath, in.TaskID)
	if err != nil {
		return access, err
	}
	if err := requireTaskInColumn(ctx, h.taskRepo, in); err != nil {
		return access, err
	}
	return access, requirePermission(ctx, permissions.CanInviteGuest(access), errOwnerOrAdminRequired)
}

// notifyGuest emails the invitation to the guest, on behalf of inviterID.
func (h *TaskGuestHandler) notifyGuest(ctx context.Context, guest models.TaskGuest, inviterID uuid.UUID) {
	inviter, err := h.userRepo.GetByID(ctx, inviterID)
	if err != nil {
		logging.Logger.Error("failed to load inviter for task guest invitation email", slog.Any("error", err))
		return
	}
	h.sendInvitationEmail(guest, inviter)
}

func (h *TaskGuestHandler) sendInvitationEmail(guest models.TaskGuest, inviter models.User) {
	if h.mailer == nil || h.invitationTplID == 0 {
		return
	}

	inviterName := inviter.Email
	if inviter.Name != nil && *inviter.Name != "" {
		inviterName = *inviter.Name
	}

	params := map[string]any{
		"INVITER_NAME":  inviterName,
		"INVITER_EMAIL": inviter.Email,
		"ACCEPT_URL":    h.frontendBaseURL + "/guest-invitations/" + guest.ID.String() + "?action=accept",
		"DECLINE_URL":   h.frontendBaseURL + "/guest-invitations/" + guest.ID.String() + "?action=decline",
	}

	safeGo(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := h.mailer.SendTemplateEmail(ctx, guest.Email, h.invitationTplID, params); err != nil {
			logging.Logger.Error("failed to send task guest invitation email", slog.Any("error", err))
		}
	})
}

type SentTaskGuestInvitationsInput struct {
	TaskPath
	PaginationInput
}

func (h *TaskGuestHandler) SentInvitations(ctx context.Context, in *SentTaskGuestInvitationsInput) (*ListOutput[models.TaskGuest], error) {
	if _, err := h.requireGuestManagement(ctx, in.TaskPath); err != nil {
		return nil, err
	}

	invitations, err := h.repo.ListSentInvitations(ctx, in.TaskID, in.Limit, in.Offset)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(invitations), nil
}

type TaskGuestPath struct {
	TaskPath
	UserID uuid.UUID `path:"userId" doc:"Guest's user ID"`
}

type SetTaskGuestRoleInput struct {
	TaskGuestPath
	Body struct {
		Role string `json:"role" enum:"view,edit"`
	}
}

func (h *TaskGuestHandler) SetRole(ctx context.Context, in *SetTaskGuestRoleInput) (*UpdatedOutput, error) {
	if _, err := h.requireGuestManagement(ctx, in.TaskPath); err != nil {
		return nil, err
	}

	if err := h.repo.SetGuestRole(ctx, in.TaskID, in.UserID, in.Body.Role); err != nil {
		return nil, repoError(ctx, err, "guest not found")
	}
	return updated(), nil
}

type RemoveTaskGuestInput struct {
	TaskGuestPath
}

func (h *TaskGuestHandler) Remove(ctx context.Context, in *RemoveTaskGuestInput) (*struct{}, error) {
	if _, err := h.requireGuestManagement(ctx, in.TaskPath); err != nil {
		return nil, err
	}

	if err := h.repo.RemoveGuest(ctx, in.TaskID, in.UserID); err != nil {
		return nil, repoError(ctx, err, "guest not found")
	}
	return nil, nil
}

type ResendTaskGuestInvitationInput struct {
	InvitationPath
}

func (h *TaskGuestHandler) Resend(ctx context.Context, in *ResendTaskGuestInvitationInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)

	invitation, err := h.repo.GetSentInvitation(ctx, in.ID, userID)
	if err != nil {
		return nil, repoError(ctx, err, "invitation not found")
	}

	access, err := h.role.ResolveAccess(ctx, invitation.WorkspaceID, invitation.TaskID, userID)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	if !permissions.CanSeeWorkspace(access) {
		return nil, notFoundError(ctx, "invitation not found")
	}
	if err := requirePermission(ctx, permissions.CanInviteGuest(access), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	guest, err := h.repo.Resend(ctx, in.ID)
	if err != nil {
		return nil, repoError(ctx, err, "invitation not found")
	}

	h.notifyGuest(ctx, guest, userID)

	return updated(), nil
}

type ReceivedTaskGuestInvitationsInput struct {
	PaginationInput
}

func (h *TaskGuestHandler) ReceivedInvitations(ctx context.Context, in *ReceivedTaskGuestInvitationsInput) (*ListOutput[models.TaskGuest], error) {
	user, err := h.userRepo.GetByID(ctx, userIDFromContext(ctx))
	if err != nil {
		return nil, repoError(ctx, err, "user not found")
	}

	invitations, err := h.repo.ListReceivedInvitations(ctx, user.Email, in.Limit, in.Offset)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(invitations), nil
}

type UpdateTaskGuestInvitationInput struct {
	InvitationPath
	Body struct {
		Status string `json:"status" enum:"accepted,declined"`
	}
}

func (h *TaskGuestHandler) UpdateInvitationStatus(ctx context.Context, in *UpdateTaskGuestInvitationInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)

	user, err := h.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, repoError(ctx, err, "user not found")
	}

	if in.Body.Status == "accepted" {
		_, err = h.repo.AcceptInvitation(ctx, in.ID, userID, user.Email)
	} else {
		_, err = h.repo.DeclineInvitation(ctx, in.ID, user.Email)
	}
	switch {
	case errors.Is(err, repository.ErrTaskGuestInvitationExpired):
		return nil, goneError(ctx, "invitation expired")
	case errors.Is(err, repository.ErrTaskGuestAlreadyHasAccess):
		return nil, conflictError(ctx, "you already have access to this task")
	case err != nil:
		return nil, repoError(ctx, err, "invitation not found")
	}
	return updated(), nil
}
