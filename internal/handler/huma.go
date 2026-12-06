package handler

import (
	"kanbano-api/internal/utils"

	"github.com/google/uuid"
)

// Path params shared by the routes, embedded in their input.

type WorkspacePath struct {
	ID uuid.UUID `path:"id" doc:"Workspace ID"`
}

type ColumnPath struct {
	WorkspacePath
	ColumnID uuid.UUID `path:"columnId" doc:"Column ID"`
}

type TaskPath struct {
	ColumnPath
	TaskID uuid.UUID `path:"taskId" doc:"Task ID"`
}

type OrganisationPath struct {
	OrgID uuid.UUID `path:"orgId" doc:"Organisation ID"`
}

type InvitationPath struct {
	ID uuid.UUID `path:"id" doc:"Invitation ID"`
}

// PaginationInput holds the limit/offset query params of a paginated list.
type PaginationInput struct {
	Limit  int `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Page size"`
	Offset int `query:"offset" default:"0" minimum:"0" doc:"Page offset"`
}

// Outputs shared by the routes.

type CreatedOutput struct {
	Body utils.CreateResponse
}

func created(id uuid.UUID) *CreatedOutput {
	return &CreatedOutput{Body: utils.CreateResponse{Status: utils.CreatedStatus, ID: &id}}
}

type UpdatedOutput struct {
	Body utils.UpdateResponse
}

func updated() *UpdatedOutput {
	return &UpdatedOutput{Body: utils.UpdateResponse{Status: utils.UpdatedStatus}}
}

// ListOutput is the output of a route answering a JSON array.
type ListOutput[T any] struct {
	Body []T
}

// list answers items, as [] rather than null when empty: the spec declares
// arrays non-nullable (huma.DefaultArrayNullable in routes.newHumaAPI).
func list[T any](items []T) *ListOutput[T] {
	if items == nil {
		items = []T{}
	}
	return &ListOutput[T]{Body: items}
}

// JSONOutput is the output of a route answering a single JSON value.
type JSONOutput[T any] struct {
	Body T
}

func jsonBody[T any](v T) *JSONOutput[T] {
	return &JSONOutput[T]{Body: v}
}
