package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Sanki-funky/tenant-service/internal/domain"
	"github.com/Sanki-funky/tenant-service/internal/usecase"
)

// locationHandlers maps HTTP requests to the location use cases. The request
// and response shapes are documented in api/openapi.yaml.
type locationHandlers struct {
	locations *usecase.Locations
	logger    *slog.Logger
}

type locationResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

func toLocationResponse(location domain.Location) locationResponse {
	return locationResponse{ID: location.ID, Name: location.Name, CreatedAt: location.CreatedAt}
}

type createLocationRequest struct {
	Name string `json:"name"`
}

// create handles POST /locations.
func (h locationHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body createLocationRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	location, err := h.locations.Create(r.Context(), body.Name)
	if err != nil {
		writeError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, toLocationResponse(location))
}

type locationListResponse struct {
	Items []locationResponse `json:"items"`
}

// list handles GET /locations.
func (h locationHandlers) list(w http.ResponseWriter, r *http.Request) {
	locations, err := h.locations.List(r.Context())
	if err != nil {
		writeError(w, r, h.logger, err)
		return
	}
	// make, not a nil slice, so an empty list is [] and not null.
	response := locationListResponse{Items: make([]locationResponse, 0, len(locations))}
	for _, location := range locations {
		response.Items = append(response.Items, toLocationResponse(location))
	}
	writeJSON(w, http.StatusOK, response)
}
