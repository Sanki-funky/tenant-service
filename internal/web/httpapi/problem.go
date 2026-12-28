package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/Sanki-funky/tenant-service/internal/domain"
)

// problem is an error response in the standard "problem details" format
// (RFC 9457), so every service reports errors the same way:
//
//	{"title": "Conflict", "status": 409, "detail": "a location with this name already exists"}
type problem struct {
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail"`
}

func writeProblem(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{Title: http.StatusText(status), Status: status, Detail: detail})
}

// writeError turns a use case error into a response. Expected errors get a
// helpful message. Anything else is a bug or an outage: it's logged, and the
// client only gets a generic message, so no internals leak.
func writeError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var invalid *domain.ValidationError
	switch {
	case errors.As(err, &invalid):
		writeProblem(w, http.StatusUnprocessableEntity, invalid.Error())
	case errors.Is(err, domain.ErrTenantNotFound):
		writeProblem(w, http.StatusNotFound, domain.ErrTenantNotFound.Error())
	case errors.Is(err, domain.ErrLocationNameTaken):
		writeProblem(w, http.StatusConflict, domain.ErrLocationNameTaken.Error())
	default:
		logger.ErrorContext(r.Context(), "request failed",
			slog.String("method", r.Method), slog.String("path", r.URL.Path), slog.Any("error", err))
		writeProblem(w, http.StatusInternalServerError, "something went wrong; try again later")
	}
}

// maxBodyBytes limits request bodies. A tenant or location is far smaller.
const maxBodyBytes = 64 << 10

// decodeJSON reads the request body into dst. It rejects unknown fields, so a
// typo such as "nmae" is an error instead of being silently ignored. The
// returned error message is safe to show the client.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var maxBytes *http.MaxBytesError
		var syntax *json.SyntaxError
		var wrongType *json.UnmarshalTypeError
		switch {
		case errors.As(err, &maxBytes):
			return fmt.Errorf("the body must be at most %d bytes", maxBytes.Limit)
		case errors.As(err, &syntax):
			return errors.New("the body is not valid JSON")
		case errors.As(err, &wrongType):
			return fmt.Errorf("%s must be a %s", wrongType.Field, wrongType.Type)
		default:
			// Unknown fields, an empty body or a cut-off body.
			return fmt.Errorf("invalid body: %v", err)
		}
	}
	if decoder.More() {
		return errors.New("the body must contain a single JSON object")
	}
	return nil
}
