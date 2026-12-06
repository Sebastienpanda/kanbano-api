package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

func SearchRoutes(api huma.API, h *handler.SearchHandler) {
	tags := []string{"search"}

	huma.Register(api, huma.Operation{
		OperationID: "search",
		Method:      http.MethodGet,
		Path:        "/search",
		Summary:     "Search workspaces, columns and tasks",
		Description: "Searches the workspaces, columns and tasks the caller sees, in their name and description, " +
			"case and accents ignored: a word, the beginning of a word, several words in any order, or a close " +
			"spelling (typo, from 3 characters). A guest only searches the tasks shared with them (and their " +
			"columns). Each result carries its workspace, and its column for a task, sorted by relevance " +
			"(score) then most recently updated. The search is not recorded: call POST /search/history once the " +
			"user validates it.",
		Tags: tags,
	}, h.Search)

	huma.Register(api, huma.Operation{
		OperationID: "list-search-history",
		Method:      http.MethodGet,
		Path:        "/search/history",
		Summary:     "List recent searches",
		Description: "Lists the caller's recent searches, most recent first.",
		Tags:        tags,
	}, h.ListHistory)

	huma.Register(api, huma.Operation{
		OperationID: "save-search-history",
		Method:      http.MethodPost,
		Path:        "/search/history",
		Summary:     "Record a search",
		Description: "Records a search in the caller's recent searches. A search already recorded (case, accents " +
			"and surrounding spaces ignored) moves back to the top, takes the new spelling and its search_count " +
			"grows. Only the 20 most recent searches are kept.",
		Tags: tags,
	}, h.SaveHistory)

	huma.Register(api, huma.Operation{
		OperationID:   "delete-search-history",
		Method:        http.MethodDelete,
		Path:          "/search/history/{id}",
		Summary:       "Delete a recent search",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusNotFound},
	}, h.DeleteHistory)

	huma.Register(api, huma.Operation{
		OperationID:   "clear-search-history",
		Method:        http.MethodDelete,
		Path:          "/search/history",
		Summary:       "Clear recent searches",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
	}, h.ClearHistory)
}
