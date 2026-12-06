package handler

import (
	"context"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/media"
	"kanbano-api/internal/models"
	"kanbano-api/internal/repository"
	"kanbano-api/internal/storage"
	"kanbano-api/internal/ws"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

// MaxAvatarUpload is the maximum size of an avatar upload request.
const MaxAvatarUpload = 5 << 20 // 5 MiB

type UserHandler struct {
	repo  *repository.UserRepository
	store *storage.Client
	hub   *ws.Hub
}

type MeResponse struct {
	models.User
	Avatar *models.AvatarSet `json:"avatar"`
}

func NewUserHandler(repo *repository.UserRepository, store *storage.Client, hub *ws.Hub) *UserHandler {
	return &UserHandler{repo: repo, store: store, hub: hub}
}

func (h *UserHandler) Me(ctx context.Context, _ *struct{}) (*JSONOutput[MeResponse], error) {
	user, err := h.repo.GetByID(ctx, userIDFromContext(ctx))
	if err != nil {
		return nil, repoError(ctx, err, "user not found")
	}
	return jsonBody(h.response(user)), nil
}

type UpdateMeInput struct {
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"100"`
	}
}

func (h *UserHandler) UpdateMe(ctx context.Context, in *UpdateMeInput) (*UpdatedOutput, error) {
	userID := userIDFromContext(ctx)

	user, err := h.repo.UpdateName(ctx, userID, in.Body.Name)
	if err != nil {
		return nil, repoError(ctx, err, "user not found")
	}

	h.broadcastUser(userID, user, ws.UserUpdated)
	return updated(), nil
}

type UploadAvatarInput struct {
	RawBody huma.MultipartFormFiles[struct {
		File huma.FormFile `form:"file" required:"true" doc:"Avatar image"`
	}]
}

func (h *UserHandler) UploadAvatar(ctx context.Context, in *UploadAvatarInput) (*UpdatedOutput, error) {
	if h.store == nil {
		return nil, unavailableError(ctx, "avatar storage unavailable")
	}

	userID := userIDFromContext(ctx)
	file := in.RawBody.Data().File
	defer func() { _ = file.Close() }()

	current, err := h.repo.GetByID(ctx, userID)
	if err != nil {
		return nil, repoError(ctx, err, "user not found")
	}

	derivatives, err := media.AvatarDerivatives(file)
	if err != nil {
		return nil, badRequestError(ctx, "invalid image")
	}

	version, err := media.NewVersion()
	if err != nil {
		return nil, internalError(ctx, err)
	}

	for _, d := range derivatives {
		key := media.AvatarObjectKey(userID, version, d.Format, d.Size)
		if err := h.store.Put(ctx, key, d.Data, d.ContentType); err != nil {
			_ = h.store.RemovePrefix(ctx, media.AvatarVersionPrefix(userID, version))
			return nil, internalError(ctx, err)
		}
	}

	user, err := h.repo.SetAvatar(ctx, userID, version)
	if err != nil {
		_ = h.store.RemovePrefix(ctx, media.AvatarVersionPrefix(userID, version))
		return nil, repoError(ctx, err, "user not found")
	}

	if old := current.AvatarVersion; old != nil && *old != "" && *old != version {
		if err := h.store.RemovePrefix(ctx, media.AvatarVersionPrefix(userID, *old)); err != nil {
			logging.Logger.Error("avatar: purge old version failed", slog.String("version", *old), slog.Any("error", err))
		}
	}

	h.broadcastUser(userID, user, ws.AvatarUpdated)
	return updated(), nil
}

func (h *UserHandler) DeleteAvatar(ctx context.Context, _ *struct{}) (*struct{}, error) {
	if h.store == nil {
		return nil, unavailableError(ctx, "avatar storage unavailable")
	}

	userID := userIDFromContext(ctx)

	if err := h.store.RemovePrefix(ctx, media.AvatarUserPrefix(userID)); err != nil {
		return nil, internalError(ctx, err)
	}

	user, err := h.repo.ClearAvatar(ctx, userID)
	if err != nil {
		return nil, repoError(ctx, err, "user not found")
	}

	h.broadcastUser(userID, user, ws.AvatarDeleted)
	return nil, nil
}

func (h *UserHandler) broadcastUser(userID uuid.UUID, user models.User, event ws.EventType) {
	h.hub.Broadcast(userID, ws.Event{Type: event, Data: h.response(user)})
}

func (h *UserHandler) response(user models.User) MeResponse {
	return MeResponse{User: user, Avatar: h.avatarSet(user)}
}

func (h *UserHandler) avatarSet(user models.User) *models.AvatarSet {
	return avatarSet(h.store, user.ID, user.AvatarVersion)
}
