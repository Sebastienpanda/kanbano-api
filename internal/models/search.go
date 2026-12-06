package models

import (
	"time"

	"github.com/google/uuid"
)

// SearchResult is a workspace, column or task matching a global search,
// along with where it lives: the workspace for a column, the workspace and
// the column for a task.
type SearchResult struct {
	Type         string             `json:"type" enum:"workspace,column,task"`
	ID           uuid.UUID          `json:"id"`
	Name         string             `json:"name"`
	Description  *string            `json:"description" doc:"Always null for a column"`
	MatchedField string             `json:"matched_field" enum:"name,description" doc:"Field that matched best"`
	Score        float64            `json:"score" doc:"Relevance, from 0 to 1: 1 for an exact name, then name starting with the query, a word starting with it, containing it, all its words, and last a close spelling (typo). A description match weighs 0.7 of a name match."`
	Workspace    SearchWorkspaceRef `json:"workspace" doc:"The workspace itself for a workspace result"`
	Column       *SearchColumnRef   `json:"column" doc:"Set for a task result only"`
}

type SearchWorkspaceRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type SearchColumnRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type SearchHistoryEntry struct {
	ID             uuid.UUID `json:"id"`
	Query          string    `json:"query"`
	SearchCount    int       `json:"search_count"`
	CreatedAt      time.Time `json:"created_at"`
	LastSearchedAt time.Time `json:"last_searched_at"`
}
