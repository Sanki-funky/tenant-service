package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Sanki-funky/tenant-service/internal/domain"
	"github.com/Sanki-funky/tenant-service/migrations"
)

// newTestPool returns a pool on a fresh, migrated test database.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := newTestDatabase(t)
	ctx := context.Background()
	if err := Migrate(ctx, databaseURL, migrations.FS, discardLogger()); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newCompany(t *testing.T, name string) domain.Tenant {
	t.Helper()
	company, err := domain.NewTenant(uuid.Must(uuid.NewV7()), name, "standard", time.Now().UTC().Truncate(time.Microsecond))
	if err != nil {
		t.Fatal(err)
	}
	return company
}

func newLocation(t *testing.T, tenantID uuid.UUID, name string) domain.Location {
	t.Helper()
	location, err := domain.NewLocation(uuid.Must(uuid.NewV7()), tenantID, name, time.Now().UTC().Truncate(time.Microsecond))
	if err != nil {
		t.Fatal(err)
	}
	return location
}

// register saves a new company with one location and returns both.
func register(t *testing.T, pool *pgxpool.Pool, name, locationName string) (domain.Tenant, domain.Location) {
	t.Helper()
	company := newCompany(t, name)
	first := newLocation(t, company.ID, locationName)
	if err := NewTenantRepository(pool).Register(context.Background(), company, first); err != nil {
		t.Fatalf("register %q: %v", name, err)
	}
	return company, first
}

func TestRegisterSavesBothTheTenantAndItsLocation(t *testing.T) {
	pool := newTestPool(t)
	company, first := register(t, pool, "Lilija", "Center")

	got, err := NewTenantRepository(pool).Get(context.Background(), company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != company {
		t.Errorf("got %+v\nwant %+v", got, company)
	}
	locations, err := NewLocationRepository(pool).List(context.Background(), company.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 1 || locations[0] != first {
		t.Errorf("got %+v\nwant [%+v]", locations, first)
	}
}

// The point of the transaction: when the location can't be saved, the tenant
// isn't saved either.
func TestRegisterSavesNothingWhenTheLocationFails(t *testing.T) {
	pool := newTestPool(t)
	repo := NewTenantRepository(pool)
	company := newCompany(t, "Lilija")
	broken := newLocation(t, company.ID, "Center")
	broken.Name = "" // breaks the CHECK constraint

	if err := repo.Register(context.Background(), company, broken); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := repo.Get(context.Background(), company.ID); !errors.Is(err, domain.ErrTenantNotFound) {
		t.Errorf("err = %v, want ErrTenantNotFound: the tenant was saved without its location", err)
	}
}

func TestTwoTenantsMayShareAName(t *testing.T) {
	pool := newTestPool(t)
	register(t, pool, "Lilija", "Center")
	register(t, pool, "Lilija", "Center")
}

func TestDuplicateLocationNameIsRejectedIgnoringCase(t *testing.T) {
	pool := newTestPool(t)
	company, _ := register(t, pool, "Lilija", "Center")
	err := NewLocationRepository(pool).Create(context.Background(), newLocation(t, company.ID, "CENTER"))
	if !errors.Is(err, domain.ErrLocationNameTaken) {
		t.Errorf("err = %v, want ErrLocationNameTaken", err)
	}
}

func TestAnUnknownTenantHasNoLocations(t *testing.T) {
	repo := NewLocationRepository(newTestPool(t))
	unknown := uuid.New()
	if err := repo.Create(context.Background(), newLocation(t, unknown, "Center")); !errors.Is(err, domain.ErrTenantNotFound) {
		t.Errorf("create: err = %v, want ErrTenantNotFound", err)
	}
	if _, err := repo.List(context.Background(), unknown, 100); !errors.Is(err, domain.ErrTenantNotFound) {
		t.Errorf("list: err = %v, want ErrTenantNotFound", err)
	}
}

// The most important property of a multi-tenant service: one company never
// sees another company's data.
func TestTenantsAreIsolated(t *testing.T) {
	pool := newTestPool(t)
	repo := NewLocationRepository(pool)
	lilija, _ := register(t, pool, "Lilija", "Center")
	bled, lake := register(t, pool, "Bled", "Lake")
	if err := repo.Create(context.Background(), newLocation(t, lilija.ID, "Old town")); err != nil {
		t.Fatal(err)
	}

	got, err := repo.List(context.Background(), bled.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != lake {
		t.Errorf("Bled sees %+v, want only its own Lake", got)
	}
}

func TestListSortsByNameIgnoringCaseAndRespectsTheLimit(t *testing.T) {
	pool := newTestPool(t)
	repo := NewLocationRepository(pool)
	company, _ := register(t, pool, "Lilija", "station")
	for _, name := range []string{"Old town", "center"} {
		if err := repo.Create(context.Background(), newLocation(t, company.ID, name)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.List(context.Background(), company.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "center" || got[1].Name != "Old town" {
		t.Errorf("got %+v, want center and Old town", got)
	}
}
