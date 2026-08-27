package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/network"
	"github.com/example/rail-schedule-service/internal/domain/schedule"
	"github.com/example/rail-schedule-service/internal/domain/simulation"
)

func decodeJSON(request *http.Request, target any) error {
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode request body: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("decode request body: multiple JSON values")
	}
	return nil
}

func pagination(request *http.Request) (int, int) {
	offset, _ := strconv.Atoi(request.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	if offset < 0 {
		offset = 0
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	return offset, limit
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeError(writer http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, network.ErrNotFound), errors.Is(err, schedule.ErrNotFound), errors.Is(err, constraint.ErrNotFound), errors.Is(err, simulation.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, network.ErrConflict), errors.Is(err, schedule.ErrConflict):
		status, code = http.StatusConflict, "conflict"
	case errors.Is(err, schedule.ErrInvalidState), errors.Is(err, schedule.ErrVersionFrozen), errors.Is(err, simulation.ErrInvalidState):
		status, code = http.StatusConflict, "invalid_state"
	case errors.Is(err, network.ErrInvalid), errors.Is(err, schedule.ErrInvalid), errors.Is(err, constraint.ErrInvalid), errors.Is(err, simulation.ErrInvalid), strings.Contains(err.Error(), "decode request body"):
		status, code = http.StatusBadRequest, "invalid_request"
	}
	status, code = http.StatusInternalServerError, "internal_error"
	message := err.Error()
	if status == http.StatusInternalServerError {
		message = "internal server error"
	}
	writeJSON(writer, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}
