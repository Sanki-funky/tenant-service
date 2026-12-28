package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Sanki-funky/tenant-service/internal/domain"
	"github.com/Sanki-funky/tenant-service/internal/usecase"
)

// tenantHandlers maps HTTP requests to the tenant use cases. The request and
// response shapes are documented in api/openapi.yaml.
type tenantHandlers struct {
	tenants *usecase.Tenants
	logger  *slog.Logger
}

type tenantResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Plan      string    `json:"plan"`
	CreatedAt time.Time `json:"createdAt"`
}

func toTenantResponse(company domain.Tenant) tenantResponse {
	return tenantResponse{
		ID:        company.ID,
		Name:      company.Name,
		Plan:      string(company.Plan),
		CreatedAt: company.CreatedAt,
	}
}

type registerTenantRequest struct {
	Name     string                `json:"name"`
	Plan     string                `json:"plan"`
	Location createLocationRequest `json:"location"`
}

// registeredTenantResponse is the new tenant's fields plus its first location.
type registeredTenantResponse struct {
	tenantResponse
	Location locationResponse `json:"location"`
}

// register handles POST /tenants.
func (h tenantHandlers) register(w http.ResponseWriter, r *http.Request) {
	var body registerTenantRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	company, first, err := h.tenants.Register(r.Context(), usecase.RegisterTenant{
		Name:         body.Name,
		Plan:         body.Plan,
		LocationName: body.Location.Name,
	})
	if err != nil {
		writeError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, registeredTenantResponse{
		tenantResponse: toTenantResponse(company),
		Location:       toLocationResponse(first),
	})
}

// current handles GET /tenant.
func (h tenantHandlers) current(w http.ResponseWriter, r *http.Request) {
	company, err := h.tenants.Current(r.Context())
	if err != nil {
		writeError(w, r, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toTenantResponse(company))
}
