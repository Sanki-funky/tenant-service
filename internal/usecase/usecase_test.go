package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Sanki-funky/tenant-service/internal/domain"
	"github.com/Sanki-funky/tenant-service/internal/tenant"
)

// fakeTenantRepo records calls instead of using a database. The PostgreSQL
// adapter has its own tests against a real database.
type fakeTenantRepo struct {
	companies []domain.Tenant
	locations []domain.Location
	askedFor  uuid.UUID
	err       error
}

func (f *fakeTenantRepo) Register(_ context.Context, company domain.Tenant, first domain.Location) error {
	if f.err != nil {
		return f.err
	}
	f.companies = append(f.companies, company)
	f.locations = append(f.locations, first)
	return nil
}

func (f *fakeTenantRepo) Get(_ context.Context, id uuid.UUID) (domain.Tenant, error) {
	f.askedFor = id
	return domain.Tenant{ID: id}, f.err
}

type fakeLocationRepo struct {
	created     []domain.Location
	listedFor   uuid.UUID
	listedLimit int
	err         error
}

func (f *fakeLocationRepo) Create(_ context.Context, location domain.Location) error {
	if f.err != nil {
		return f.err
	}
	f.created = append(f.created, location)
	return nil
}

func (f *fakeLocationRepo) List(_ context.Context, tenantID uuid.UUID, limit int) ([]domain.Location, error) {
	f.listedFor, f.listedLimit = tenantID, limit
	return []domain.Location{{Name: "Center"}}, f.err
}

var (
	tenantA  = uuid.MustParse("0193f3c2-1111-7000-8000-00000000000a")
	firstID  = uuid.MustParse("0193f3c2-2222-7000-8000-000000000001")
	secondID = uuid.MustParse("0193f3c2-2222-7000-8000-000000000002")
	// fixedNow has nanoseconds and a zone other than UTC, to check that both
	// are normalized to wantTime.
	fixedNow = time.Date(2026, 12, 28, 10, 0, 0, 123456789, time.FixedZone("CET", 3600))
	wantTime = time.Date(2026, 12, 28, 9, 0, 0, 123456000, time.UTC)
)

func newTestTenants(repo *fakeTenantRepo) *Tenants {
	s := NewTenants(repo)
	ids := []uuid.UUID{firstID, secondID}
	s.newID = func() (uuid.UUID, error) {
		id := ids[0]
		ids = ids[1:]
		return id, nil
	}
	s.now = func() time.Time { return fixedNow }
	return s
}

func newTestLocations(repo *fakeLocationRepo) *Locations {
	s := NewLocations(repo)
	s.newID = func() (uuid.UUID, error) { return firstID, nil }
	s.now = func() time.Time { return fixedNow }
	return s
}

func TestRegisterSavesTheTenantWithItsFirstLocation(t *testing.T) {
	repo := &fakeTenantRepo{}
	// No tenant in the context: registering is how a tenant comes to exist.
	company, first, err := newTestTenants(repo).Register(context.Background(),
		RegisterTenant{Name: " Lilija ", Plan: "premium", LocationName: "Center"})
	if err != nil {
		t.Fatal(err)
	}
	wantCompany := domain.Tenant{ID: firstID, Name: "Lilija", Plan: domain.Premium, CreatedAt: wantTime}
	wantFirst := domain.Location{ID: secondID, TenantID: firstID, Name: "Center", CreatedAt: wantTime}
	if company != wantCompany || first != wantFirst {
		t.Errorf("got %+v and %+v\nwant %+v and %+v", company, first, wantCompany, wantFirst)
	}
	if len(repo.companies) != 1 || repo.companies[0] != wantCompany ||
		len(repo.locations) != 1 || repo.locations[0] != wantFirst {
		t.Errorf("saved %+v and %+v", repo.companies, repo.locations)
	}
}

func TestRegisterUsesTimeOrderedIDs(t *testing.T) {
	company, first, err := NewTenants(&fakeTenantRepo{}).Register(context.Background(),
		RegisterTenant{Name: "Lilija", Plan: "standard", LocationName: "Center"})
	if err != nil {
		t.Fatal(err)
	}
	if company.ID.Version() != 7 || first.ID.Version() != 7 || company.ID == first.ID {
		t.Errorf("ids %s and %s, want two different version 7 UUIDs", company.ID, first.ID)
	}
}

func TestRegisterDoesNotSaveInvalidInput(t *testing.T) {
	tests := []struct {
		name, wantField string
		input           RegisterTenant
	}{
		{"no name", "name", RegisterTenant{Plan: "standard", LocationName: "Center"}},
		{"unknown plan", "plan", RegisterTenant{Name: "Lilija", Plan: "free", LocationName: "Center"}},
		{"no location name", "location.name", RegisterTenant{Name: "Lilija", Plan: "standard"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &fakeTenantRepo{}
			_, _, err := newTestTenants(repo).Register(context.Background(), test.input)
			var invalid *domain.ValidationError
			if !errors.As(err, &invalid) || invalid.Field != test.wantField {
				t.Errorf("err = %v, want a ValidationError for %q", err, test.wantField)
			}
			if len(repo.companies) != 0 {
				t.Error("saved an invalid tenant")
			}
		})
	}
}

func TestCurrentAsksForTheContextTenant(t *testing.T) {
	repo := &fakeTenantRepo{}
	company, err := newTestTenants(repo).Current(tenant.WithID(context.Background(), tenantA))
	if err != nil {
		t.Fatal(err)
	}
	if repo.askedFor != tenantA || company.ID != tenantA {
		t.Errorf("asked for %s and got %s, want %s", repo.askedFor, company.ID, tenantA)
	}
}

func TestCreateLocationSavesItForTheContextTenant(t *testing.T) {
	repo := &fakeLocationRepo{}
	got, err := newTestLocations(repo).Create(tenant.WithID(context.Background(), tenantA), " Old  town ")
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Location{ID: firstID, TenantID: tenantA, Name: "Old town", CreatedAt: wantTime}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if len(repo.created) != 1 || repo.created[0] != want {
		t.Errorf("saved %+v, want exactly %+v", repo.created, want)
	}
}

func TestCreateLocationPassesOnRepositoryErrors(t *testing.T) {
	repo := &fakeLocationRepo{err: domain.ErrLocationNameTaken}
	_, err := newTestLocations(repo).Create(tenant.WithID(context.Background(), tenantA), "Center")
	if !errors.Is(err, domain.ErrLocationNameTaken) {
		t.Errorf("err = %v, want ErrLocationNameTaken", err)
	}
}

func TestListLocationsAsksForTheContextTenant(t *testing.T) {
	repo := &fakeLocationRepo{}
	got, err := newTestLocations(repo).List(tenant.WithID(context.Background(), tenantA))
	if err != nil {
		t.Fatal(err)
	}
	if repo.listedFor != tenantA || repo.listedLimit != MaxListedLocations || len(got) != 1 {
		t.Errorf("listed %d for %s and got %v", repo.listedLimit, repo.listedFor, got)
	}
}

func TestOperationsNeedATenant(t *testing.T) {
	ctx := context.Background()
	repo := &fakeLocationRepo{}
	_, currentErr := newTestTenants(&fakeTenantRepo{}).Current(ctx)
	_, createErr := newTestLocations(repo).Create(ctx, "Center")
	_, listErr := newTestLocations(repo).List(ctx)
	for name, err := range map[string]error{"Current": currentErr, "Create": createErr, "List": listErr} {
		if !errors.Is(err, tenant.ErrMissing) {
			t.Errorf("%s: err = %v, want tenant.ErrMissing", name, err)
		}
	}
	if len(repo.created) != 0 {
		t.Error("saved a location without a tenant")
	}
}
