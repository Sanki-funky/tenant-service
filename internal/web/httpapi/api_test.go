package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/google/uuid"

	"github.com/Sanki-funky/tenant-service/internal/domain"
)

// memoryStore is the data behind the in-memory repositories, enough to test
// the HTTP layer without a database. It enforces the same rules as the tables.
type memoryStore struct {
	mu        sync.Mutex
	companies map[uuid.UUID]domain.Tenant
	locations []domain.Location
	err       error // returned by every call when set
	hangs     bool  // every call waits until its context ends, like a database that stopped answering
}

// fail returns the error a call should end with, or nil if it should go on.
func (m *memoryStore) fail(ctx context.Context) error {
	if m.hangs {
		<-ctx.Done()
		return ctx.Err()
	}
	return m.err
}

// memoryTenants implements usecase.TenantRepository.
type memoryTenants struct{ *memoryStore }

func (m memoryTenants) Register(ctx context.Context, company domain.Tenant, first domain.Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.fail(ctx); err != nil {
		return err
	}
	m.companies[company.ID] = company
	m.locations = append(m.locations, first)
	return nil
}

func (m memoryTenants) Get(ctx context.Context, id uuid.UUID) (domain.Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.fail(ctx); err != nil {
		return domain.Tenant{}, err
	}
	company, ok := m.companies[id]
	if !ok {
		return domain.Tenant{}, domain.ErrTenantNotFound
	}
	return company, nil
}

// memoryLocations implements usecase.LocationRepository.
type memoryLocations struct{ *memoryStore }

func (m memoryLocations) Create(ctx context.Context, location domain.Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.fail(ctx); err != nil {
		return err
	}
	if _, ok := m.companies[location.TenantID]; !ok {
		return domain.ErrTenantNotFound
	}
	for _, existing := range m.locations {
		if existing.TenantID == location.TenantID && strings.EqualFold(existing.Name, location.Name) {
			return domain.ErrLocationNameTaken
		}
	}
	m.locations = append(m.locations, location)
	return nil
}

func (m memoryLocations) List(ctx context.Context, tenantID uuid.UUID, limit int) ([]domain.Location, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.fail(ctx); err != nil {
		return nil, err
	}
	if _, ok := m.companies[tenantID]; !ok {
		return nil, domain.ErrTenantNotFound
	}
	var found []domain.Location
	for _, location := range m.locations {
		if location.TenantID == tenantID && len(found) < limit {
			found = append(found, location)
		}
	}
	return found, nil
}

// unknownTenant is a valid UUID that no company has.
const unknownTenant = "0193f3c2-1111-7000-8000-00000000000a"

// call sends a request as the given tenant; an empty tenant sends no header.
func (api testAPI) call(method, path, tenantID, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if tenantID != "" {
		request.Header.Set(TenantHeader, tenantID)
	}
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	api.handler.ServeHTTP(response, request)
	return response
}

// register creates a company through the API and returns its id.
func (api testAPI) register(t *testing.T, name, location string) string {
	t.Helper()
	response := api.call(http.MethodPost, "/tenants", "",
		`{"name": "`+name+`", "plan": "standard", "location": {"name": "`+location+`"}}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("register %q: status = %d, body %s", name, response.Code, response.Body.String())
	}
	return decode[registeredTenantResponse](t, response).ID.String()
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not the expected JSON: %v", response.Body.String(), err)
	}
	return body
}

func expectProblem(t *testing.T, response *httptest.ResponseRecorder, status int, detailContains string) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d; body %s", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	body := decode[problem](t, response)
	if body.Status != status || !strings.Contains(body.Detail, detailContains) {
		t.Errorf("problem = %+v, want status %d and a detail containing %q", body, status, detailContains)
	}
}

func TestRegisterTenant(t *testing.T) {
	api := newTestAPI()
	response := api.call(http.MethodPost, "/tenants", "",
		`{"name": " Kavarna  Lilija ", "plan": "premium", "location": {"name": "Center"}}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", response.Code, response.Body.String())
	}
	got := decode[map[string]any](t, response)
	location, _ := got["location"].(map[string]any)
	if got["name"] != "Kavarna Lilija" || got["plan"] != "premium" || got["id"] == nil || got["createdAt"] == nil {
		t.Errorf("body = %v", got)
	}
	if location["name"] != "Center" || location["id"] == nil {
		t.Errorf("location = %v, want Center with an id", location)
	}
}

func TestRegisterTenantRejectsBadRequests(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
		detail     string
	}{
		{"not JSON", `name=Lilija`, http.StatusBadRequest, "not valid JSON"},
		{"empty body", ``, http.StatusBadRequest, "invalid body"},
		{"unknown field", `{"nmae": "Lilija"}`, http.StatusBadRequest, "nmae"},
		{"client picks the id", `{"id": "` + unknownTenant + `", "name": "Lilija"}`, http.StatusBadRequest, "id"},
		{"wrong type", `{"name": 5}`, http.StatusBadRequest, "name must be a string"},
		{"wrong type inside location", `{"location": {"name": 5}}`, http.StatusBadRequest, "location.name must be a string"},
		{"location is not an object", `{"location": "Center"}`, http.StatusBadRequest, "location must be an object"},
		{"body is not an object", `[]`, http.StatusBadRequest, "the body must be an object"},
		{"stray brace after the object", `{"name": "Lilija", "plan": "standard", "location": {"name": "Center"}}}`, http.StatusBadRequest, "single JSON object"},
		{"two objects", `{"name": "Lilija", "plan": "standard", "location": {"name": "Center"}} {}`, http.StatusBadRequest, "single JSON object"},
		{"empty name", `{"name": " ", "plan": "standard", "location": {"name": "Center"}}`, http.StatusUnprocessableEntity, "name: must not be empty"},
		{"control character in the name", `{"name": "Lil\u0000ija", "plan": "standard", "location": {"name": "Center"}}`, http.StatusUnprocessableEntity, "name: must not contain control characters"},
		{"unknown plan", `{"name": "Lilija", "plan": "free", "location": {"name": "Center"}}`, http.StatusUnprocessableEntity, "plan: must be"},
		{"no location", `{"name": "Lilija", "plan": "standard"}`, http.StatusUnprocessableEntity, "location.name: must not be empty"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			api := newTestAPI()
			expectProblem(t, api.call(http.MethodPost, "/tenants", "", test.body), test.status, test.detail)
			if len(api.store.companies) != 0 || len(api.store.locations) != 0 {
				t.Error("something was stored")
			}
		})
	}
}

func TestGetTenantReturnsTheCallersCompany(t *testing.T) {
	api := newTestAPI()
	lilija := api.register(t, "Lilija", "Center")
	bled := api.register(t, "Bled", "Lake")
	for id, name := range map[string]string{lilija: "Lilija", bled: "Bled"} {
		response := api.call(http.MethodGet, "/tenant", id, "")
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", response.Code, response.Body.String())
		}
		if got := decode[tenantResponse](t, response); got.ID.String() != id || got.Name != name {
			t.Errorf("got %+v, want %s", got, name)
		}
	}
}

func TestCreateAndListLocations(t *testing.T) {
	api := newTestAPI()
	lilija := api.register(t, "Lilija", "Center")
	response := api.call(http.MethodPost, "/locations", lilija, `{"name": "Old town"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", response.Code, response.Body.String())
	}
	if _, leaked := decode[map[string]any](t, response)["tenantId"]; leaked {
		t.Error("the response includes the tenant id")
	}
	got := decode[locationListResponse](t, api.call(http.MethodGet, "/locations", lilija, ""))
	if len(got.Items) != 2 {
		t.Errorf("items = %+v, want Center and Old town", got.Items)
	}
}

func TestCreateLocationWithATakenName(t *testing.T) {
	api := newTestAPI()
	lilija := api.register(t, "Lilija", "Center")
	expectProblem(t, api.call(http.MethodPost, "/locations", lilija, `{"name": "CENTER"}`), http.StatusConflict, "already exists")
}

func TestCreateLocationWithoutAName(t *testing.T) {
	api := newTestAPI()
	lilija := api.register(t, "Lilija", "Center")
	expectProblem(t, api.call(http.MethodPost, "/locations", lilija, `{}`), http.StatusUnprocessableEntity, "name: must not be empty")
}

func TestTenantsOnlySeeTheirOwnLocations(t *testing.T) {
	api := newTestAPI()
	lilija := api.register(t, "Lilija", "Center")
	bled := api.register(t, "Bled", "Lake")
	// The same name is allowed for another tenant.
	if response := api.call(http.MethodPost, "/locations", bled, `{"name": "Center"}`); response.Code != http.StatusCreated {
		t.Fatalf("Bled could not create Center: %d %s", response.Code, response.Body.String())
	}
	listA := decode[locationListResponse](t, api.call(http.MethodGet, "/locations", lilija, ""))
	listB := decode[locationListResponse](t, api.call(http.MethodGet, "/locations", bled, ""))
	if len(listA.Items) != 1 || len(listB.Items) != 2 {
		t.Errorf("Lilija sees %d locations, Bled sees %d; want 1 and 2", len(listA.Items), len(listB.Items))
	}
}

// tenantRoutes is every route that needs a tenant.
var tenantRoutes = []struct{ method, path, body string }{
	{http.MethodGet, "/tenant", ""},
	{http.MethodGet, "/locations", ""},
	{http.MethodPost, "/locations", `{"name": "Center"}`},
}

func TestAnUnknownTenantIsNotFound(t *testing.T) {
	for _, route := range tenantRoutes {
		t.Run(route.method+route.path, func(t *testing.T) {
			response := newTestAPI().call(route.method, route.path, unknownTenant, route.body)
			expectProblem(t, response, http.StatusNotFound, "doesn't exist")
		})
	}
}

func TestRoutesNeedAValidTenantHeader(t *testing.T) {
	tests := []struct{ name, tenantID, detail string }{
		{"missing", "", "is required"},
		{"not a UUID", "lilija", "must be a UUID"},
		{"nil UUID", "00000000-0000-0000-0000-000000000000", "must be a UUID"},
		{"URN form", "urn:uuid:" + unknownTenant, "must be a UUID"},
	}
	for _, test := range tests {
		for _, route := range tenantRoutes {
			t.Run(test.name+" "+route.method+route.path, func(t *testing.T) {
				response := newTestAPI().call(route.method, route.path, test.tenantID, route.body)
				expectProblem(t, response, http.StatusBadRequest, test.detail)
			})
		}
	}
}

func TestUnexpectedErrorsAreLoggedButNotShown(t *testing.T) {
	api := newTestAPI()
	api.store.err = errors.New("connection to 10.0.0.7 refused")
	response := api.call(http.MethodGet, "/tenant", unknownTenant, "")
	expectProblem(t, response, http.StatusInternalServerError, "something went wrong")
	if strings.Contains(response.Body.String(), "10.0.0.7") {
		t.Error("the response shows the internal error")
	}
	if !strings.Contains(api.logs.String(), "10.0.0.7") {
		t.Error("the internal error was not logged")
	}
	if !strings.Contains(api.logs.String(), `"tenant_id":"`+unknownTenant+`"`) {
		t.Error("the log doesn't say which tenant was affected")
	}
}

// A database that stops answering must not hold requests forever.
func TestEveryRouteGivesUpOnAHangingDatabase(t *testing.T) {
	routes := append([]struct{ method, path, body string }{
		{http.MethodPost, "/tenants", `{"name": "Lilija", "plan": "standard", "location": {"name": "Center"}}`},
	}, tenantRoutes...)
	for _, route := range routes {
		t.Run(route.method+route.path, func(t *testing.T) {
			// Time in the bubble is fake, so the test doesn't really wait. A
			// route without a deadline fails with "deadlock".
			synctest.Test(t, func(t *testing.T) {
				api := newTestAPI()
				api.store.hangs = true
				response := api.call(route.method, route.path, unknownTenant, route.body)
				expectProblem(t, response, http.StatusInternalServerError, "something went wrong")
			})
		})
	}
}
