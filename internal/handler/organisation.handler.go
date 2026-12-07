package handler

import (
	"context"
	"errors"
	"kanbano-api/internal/brevo"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/models"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"
	"kanbano-api/internal/storage"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

type OrganisationHandler struct {
	repo            *repository.OrganisationRepository
	userRepo        *repository.UserRepository
	store           *storage.Client
	mailer          *brevo.Client
	invitationTplID int
	frontendBaseURL string
	billing         *BillingHandler
}

type OrganisationHandlerConfig struct {
	Repo            *repository.OrganisationRepository
	UserRepo        *repository.UserRepository
	Store           *storage.Client
	Mailer          *brevo.Client
	InvitationTplID int
	FrontendBaseURL string
	Billing         *BillingHandler
}

func NewOrganisationHandler(cfg OrganisationHandlerConfig) *OrganisationHandler {
	return &OrganisationHandler{
		repo:            cfg.Repo,
		userRepo:        cfg.UserRepo,
		store:           cfg.Store,
		mailer:          cfg.Mailer,
		invitationTplID: cfg.InvitationTplID,
		frontendBaseURL: cfg.FrontendBaseURL,
		billing:         cfg.Billing,
	}
}

type OrganisationResponse struct {
	ID      uuid.UUID        `json:"id"`
	Name    string           `json:"name"`
	UserID  uuid.UUID        `json:"user_id"`
	Role    string           `json:"role" enum:"owner,admin,member"`
	Members []MemberResponse `json:"members"`
}

type MemberResponse struct {
	ID       uuid.UUID         `json:"id"`
	Name     string            `json:"name"`
	Avatar   *models.AvatarSet `json:"avatar"`
	JoinedAt *time.Time        `json:"joined_at"`
	Role     string            `json:"role" enum:"owner,admin,member"`
}

// requireOrganisation resolves the caller's role in the organisation.
// Answers a 404 if the organisation does not exist for the caller.
func (h *OrganisationHandler) requireOrganisation(ctx context.Context, organisationID uuid.UUID) (string, error) {
	role, err := h.repo.GetRole(ctx, organisationID, userIDFromContext(ctx))
	if err != nil {
		return "", repoError(ctx, err, "organisation not found")
	}
	return role, nil
}

func (h *OrganisationHandler) List(ctx context.Context, _ *struct{}) (*ListOutput[models.OrganisationSummary], error) {
	organisations, err := h.repo.ListForUser(ctx, userIDFromContext(ctx))
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(organisations), nil
}

type GetOrganisationInput struct {
	OrganisationPath
}

func (h *OrganisationHandler) Get(ctx context.Context, in *GetOrganisationInput) (*JSONOutput[OrganisationResponse], error) {
	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	organisation, err := h.repo.Get(ctx, in.OrgID)
	if err != nil {
		return nil, repoError(ctx, err, "organisation not found")
	}
	return jsonBody(h.response(organisation, role)), nil
}

func (h *OrganisationHandler) response(org models.Organisation, role string) OrganisationResponse {
	members := make([]MemberResponse, len(org.Members))
	for i, m := range org.Members {
		name := "Anonyme"
		if m.Name != nil && *m.Name != "" {
			name = *m.Name
		}
		members[i] = MemberResponse{
			ID:       m.ID,
			Name:     name,
			Avatar:   avatarSet(h.store, m.ID, m.AvatarVersion),
			JoinedAt: m.JoinedAt,
			Role:     m.Role,
		}
	}
	return OrganisationResponse{ID: org.ID, Name: org.Name, UserID: org.UserID, Role: role, Members: members}
}

type UpdateOrganisationInput struct {
	OrganisationPath
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"255"`
	}
}

func (h *OrganisationHandler) Update(ctx context.Context, in *UpdateOrganisationInput) (*UpdatedOutput, error) {
	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanManageOrg(role), errOwnerRequired); err != nil {
		return nil, err
	}

	if err := h.repo.Rename(ctx, in.OrgID, in.Body.Name); err != nil {
		return nil, repoError(ctx, err, "organisation not found")
	}
	return updated(), nil
}

type DeleteOrganisationInput struct {
	OrganisationPath
}

func (h *OrganisationHandler) Delete(ctx context.Context, in *DeleteOrganisationInput) (*struct{}, error) {
	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanManageOrg(role), errOwnerRequired); err != nil {
		return nil, err
	}

	if err := h.repo.SoftDelete(ctx, in.OrgID, userIDFromContext(ctx)); err != nil {
		return nil, repoError(ctx, err, "organisation not found")
	}
	h.billing.syncMembersLater(userIDFromContext(ctx))
	return nil, nil
}

type OrganisationMemberPath struct {
	OrganisationPath
	MemberID uuid.UUID `path:"memberId" doc:"Member ID (user ID)"`
}

type SetMemberRoleInput struct {
	OrganisationMemberPath
	Body struct {
		Role string `json:"role" enum:"admin,member"`
	}
}

func (h *OrganisationHandler) SetMemberRole(ctx context.Context, in *SetMemberRoleInput) (*UpdatedOutput, error) {
	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanManageOrg(role), errOwnerRequired); err != nil {
		return nil, err
	}
	if err := requirePermission(ctx, in.MemberID != userIDFromContext(ctx), "cannot change your own role"); err != nil {
		return nil, err
	}

	if err := h.repo.SetMemberRole(ctx, in.OrgID, in.MemberID, in.Body.Role); err != nil {
		return nil, repoError(ctx, err, "member not found")
	}
	return updated(), nil
}

type RemoveMemberInput struct {
	OrganisationMemberPath
}

func (h *OrganisationHandler) RemoveMember(ctx context.Context, in *RemoveMemberInput) (*struct{}, error) {
	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanManageOrg(role), errOwnerRequired); err != nil {
		return nil, err
	}
	if err := requirePermission(ctx, in.MemberID != userIDFromContext(ctx), "cannot remove yourself"); err != nil {
		return nil, err
	}

	if err := h.repo.RemoveMember(ctx, in.OrgID, in.MemberID); err != nil {
		return nil, repoError(ctx, err, "member not found")
	}
	h.billing.syncMembersLater(userIDFromContext(ctx))
	return nil, nil
}

type MemberProfileResponse struct {
	ID         uuid.UUID              `json:"id"`
	Email      string                 `json:"email"`
	Name       string                 `json:"name"`
	Avatar     *models.AvatarSet      `json:"avatar"`
	Role       string                 `json:"role" enum:"owner,admin,member"`
	Workspaces []models.WorkspaceRole `json:"workspaces"`
}

type MemberProfileInput struct {
	OrganisationMemberPath
}

func (h *OrganisationHandler) MemberProfile(ctx context.Context, in *MemberProfileInput) (*JSONOutput[MemberProfileResponse], error) {
	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanViewMemberAccess(role), errOwnerOrAdminRequired); err != nil {
		return nil, err
	}

	profile, err := h.repo.GetMemberProfile(ctx, in.OrgID, userIDFromContext(ctx), in.MemberID)
	if err != nil {
		return nil, repoError(ctx, err, "member not found")
	}

	name := "Anonyme"
	if profile.Name != nil && *profile.Name != "" {
		name = *profile.Name
	}

	return jsonBody(MemberProfileResponse{
		ID:         profile.ID,
		Email:      profile.Email,
		Name:       name,
		Avatar:     avatarSet(h.store, profile.ID, profile.AvatarVersion),
		Role:       profile.Role,
		Workspaces: profile.Workspaces,
	}), nil
}

type InviteInput struct {
	OrganisationPath
	Body struct {
		Email string  `json:"email" format:"email"`
		Role  *string `json:"role,omitempty" enum:"admin,member" doc:"Organisation role granted on acceptance, 'member' by default"`
	}
}

func (h *OrganisationHandler) Invite(ctx context.Context, in *InviteInput) (*CreatedOutput, error) {
	userID := userIDFromContext(ctx)

	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanManageOrg(role), errOwnerRequired); err != nil {
		return nil, err
	}
	if err := h.billing.requireMembersAllowed(ctx, userID); err != nil {
		return nil, err
	}

	invitation, err := h.repo.CreateInvitation(ctx, repository.InvitationParams{
		OrganisationID: in.OrgID,
		Email:          in.Body.Email,
		InvitedBy:      userID,
		Role:           in.Body.Role,
	})
	switch {
	case errors.Is(err, repository.ErrInvitationAlreadyPending):
		return nil, conflictError(ctx, "an invitation is already pending for this email")
	case errors.Is(err, repository.ErrAlreadyOrganisationMember):
		return nil, conflictError(ctx, "this user already belongs to the organisation")
	case err != nil:
		return nil, internalError(ctx, err)
	}

	inviter, err := h.userRepo.GetByID(ctx, userID)
	if err != nil {
		logging.Logger.Error("failed to load inviter for invitation email", slog.Any("error", err))
	} else {
		h.sendInvitationEmail(invitation, inviter)
	}

	return created(invitation.ID), nil
}

func (h *OrganisationHandler) sendInvitationEmail(invitation models.OrganisationInvitation, inviter models.User) {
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
		"ACCEPT_URL":    h.frontendBaseURL + "/invitations/" + invitation.ID.String() + "?action=accept",
		"DECLINE_URL":   h.frontendBaseURL + "/invitations/" + invitation.ID.String() + "?action=decline",
	}

	safeGo(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := h.mailer.SendTemplateEmail(ctx, invitation.Email, h.invitationTplID, params); err != nil {
			logging.Logger.Error("failed to send invitation email", slog.Any("error", err))
		}
	})
}

type SentOrganisationInvitationsInput struct {
	OrganisationPath
	PaginationInput
}

func (h *OrganisationHandler) SentInvitations(ctx context.Context, in *SentOrganisationInvitationsInput) (*ListOutput[models.OrganisationInvitation], error) {
	role, err := h.requireOrganisation(ctx, in.OrgID)
	if err != nil {
		return nil, err
	}

	if err := requirePermission(ctx, permissions.CanManageOrg(role), errOwnerRequired); err != nil {
		return nil, err
	}

	invitations, err := h.repo.ListSentInvitations(ctx, in.OrgID, in.Limit, in.Offset)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return list(invitations), nil
}

type ReceivedOrganisationInvitationsInput struct {
	PaginationInput
}

func (h *OrganisationHandler) ReceivedInvitations(ctx context.Context, in *ReceivedOrganisationInvitationsInput) (*ListOutput[models.OrganisationInvitation], error) {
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

type UpdateOrganisationInvitationInput struct {
	InvitationPath
	Body struct {
		Status string `json:"status" enum:"accepted,declined"`
	}
}

func (h *OrganisationHandler) UpdateInvitationStatus(ctx context.Context, in *UpdateOrganisationInvitationInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)

	user, err := h.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, repoError(ctx, err, "user not found")
	}

	if in.Body.Status != "accepted" {
		if _, err := h.repo.DeclineInvitation(ctx, in.ID, user.Email); err != nil {
			return nil, repoError(ctx, err, "invitation not found")
		}
		return updated(), nil
	}

	invitation, err := h.repo.AcceptInvitation(ctx, in.ID, userID, user.Email)
	if err != nil {
		return nil, repoError(ctx, err, "invitation not found")
	}
	ownerID, err := h.billing.repo.OrganisationOwner(ctx, invitation.OrganisationID)
	if err != nil {
		logging.Logger.Error("failed to find organisation owner to bill the new member", slog.Any("error", err))
	} else {
		h.billing.syncMembersLater(ownerID)
	}
	return updated(), nil
}
