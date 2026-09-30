package handler

import (
	"context"
	"kanbano-api/internal/middleware"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"

	"github.com/google/uuid"
)

func userIDFromContext(ctx context.Context) uuid.UUID {
	// middleware.AuthRequired always sets UserIDKey to a valid UUID string
	// before a handler runs; a panic here signals a middleware wiring bug.
	//nolint:forcetypeassert,errcheck // invariant guaranteed by AuthRequired
	return uuid.MustParse(ctx.Value(middleware.UserIDKey).(string))
}

// requireWorkspace resolves the caller's roles on the workspace, along with
// their guest role on taskID unless it is uuid.Nil. Answers a 404 if the
// workspace does not exist for the caller (permissions.CanSeeWorkspace).
func requireWorkspace(ctx context.Context, roleRepo *repository.RoleRepository, workspaceID, taskID uuid.UUID) (permissions.Access, error) {
	access, err := roleRepo.ResolveAccess(ctx, workspaceID, taskID, userIDFromContext(ctx))
	if err != nil {
		return access, internalError(ctx, err)
	}
	if !permissions.CanSeeWorkspace(access) {
		return access, notFoundError(ctx, "workspace not found")
	}
	return access, nil
}

// requirePermission answers a 403 with message when the caller is not
// allowed.
func requirePermission(ctx context.Context, allowed bool, message string) error {
	if !allowed {
		return forbiddenError(ctx, message)
	}
	return nil
}

// Messages of the 403 answered by requirePermission.
const (
	errEditAccessRequired   = "edit access required"
	errOwnerOrAdminRequired = "organisation owner or admin required"
	errOwnerRequired        = "organisation owner required"
	errGuestLimitedToTasks  = "guest access is limited to shared tasks"
)
