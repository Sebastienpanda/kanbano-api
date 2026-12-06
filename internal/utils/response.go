package utils

import (
	"encoding/json"
	"kanbano-api/internal/logging"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
)

const CreatedStatus = "created"

type CreateResponse struct {
	ID     *uuid.UUID `json:"id,omitempty"`
	Status string     `json:"status"`
}

func RespondJSON(w http.ResponseWriter, statusCode int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	enc := json.NewEncoder(w)
	err := enc.Encode(v)
	if err != nil {
		logging.Logger.Error("could not encode response", slog.Any("error", err))
		RespondError(w, http.StatusInternalServerError, "could not write response")
		return
	}
}

const UpdatedStatus = "updated"

type UpdateResponse struct {
	Status string `json:"status"`
}

type ErrorResponse struct {
	Error string   `json:"error"`
	Args  []string `json:"args"`
}

func RespondError(w http.ResponseWriter, statusCode int, errorMessage string, args ...string) {
	RespondJSON(w, statusCode, ErrorResponse{Error: errorMessage, Args: args})
}
