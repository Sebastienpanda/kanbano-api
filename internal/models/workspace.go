package models

import (
	"time"

	"github.com/google/uuid"
)

type Workspace struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Description    *string    `json:"description"`
	OrganisationID uuid.UUID  `json:"organisation_id"`
	CreatedBy      uuid.UUID  `json:"created_by"`
	UpdatedBy      *uuid.UUID `json:"updated_by"`
	DeletedBy      *uuid.UUID `json:"deleted_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
}

type WorkspaceName struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type WorkspaceSearchResult struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
}

type WorkspaceDetail struct {
	ID             uuid.UUID         `json:"id"`
	OrganisationID uuid.UUID         `json:"organisation_id"`
	Name           string            `json:"name"`
	Description    *string           `json:"description"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      *time.Time        `json:"updated_at"`
	Members        []WorkspaceMember `json:"members"`
	Columns        []ColumnWithTasks `json:"columns"`
}

// WorkspaceMember is an admin or member granted access to a workspace
// (workspace_members.visibility = 'public'). The owner, who sees every
// workspace of the organisation, is never listed.
type WorkspaceMember struct {
	ID               uuid.UUID  `json:"id"`
	Name             *string    `json:"name"`
	Email            string     `json:"email"`
	AvatarVersion    *string    `json:"-"`
	Avatar           *AvatarSet `json:"avatar"`
	Role             string     `json:"role" enum:"view,edit"`
	OrganisationRole string     `json:"organisation_role" enum:"admin,member"`
}

type ColumnWithTasks struct {
	ID        uuid.UUID     `json:"id"`
	Name      string        `json:"name"`
	Position  int           `json:"position"`
	CreatedBy uuid.UUID     `json:"created_by"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt *time.Time    `json:"updated_at"`
	Tasks     []TaskWithTag `json:"tasks"`
}

type TaskWithTag struct {
	ID            uuid.UUID          `json:"id"`
	Name          string             `json:"name"`
	Description   *string            `json:"description"`
	Position      int                `json:"position"`
	ColumnID      uuid.UUID          `json:"column_id"`
	TagID         *uuid.UUID         `json:"tag_id"`
	Status        *string            `json:"status" enum:"À faire,En cours,Terminé"`
	CreatedBy     uuid.UUID          `json:"created_by"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     *time.Time         `json:"updated_at"`
	Tag           *TagName           `json:"tag"`
	AssignedUsers []TaskAssignedUser `json:"assigned_users"`
}
