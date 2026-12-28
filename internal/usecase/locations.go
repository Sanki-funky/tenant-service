package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Sanki-funky/tenant-service/internal/domain"
	"github.com/Sanki-funky/tenant-service/internal/tenant"
)

// MaxListedLocations is the most locations List returns.
const MaxListedLocations = 100

// LocationRepository stores locations. Every method works inside one tenant
// and returns domain.ErrTenantNotFound when that tenant doesn't exist. The
// PostgreSQL adapter implements it.
type LocationRepository interface {
	// Create saves a new location. It returns domain.ErrLocationNameTaken when
	// the tenant already has one with the same name, ignoring case.
	Create(ctx context.Context, location domain.Location) error
	// List returns the tenant's locations sorted by name, ignoring case, at
	// most limit of them.
	List(ctx context.Context, tenantID uuid.UUID, limit int) ([]domain.Location, error)
}

// Locations is the create and list operations for locations.
type Locations struct {
	repo  LocationRepository
	newID func() (uuid.UUID, error)
	now   func() time.Time
}

func NewLocations(repo LocationRepository) *Locations {
	return &Locations{repo: repo, newID: uuid.NewV7, now: time.Now}
}

// Create adds a location to the current tenant.
func (s *Locations) Create(ctx context.Context, name string) (domain.Location, error) {
	tenantID, err := tenant.FromContext(ctx)
	if err != nil {
		return domain.Location{}, err
	}
	id, err := s.newID()
	if err != nil {
		return domain.Location{}, fmt.Errorf("generate id: %w", err)
	}
	location, err := domain.NewLocation(id, tenantID, name, timestamp(s.now))
	if err != nil {
		return domain.Location{}, err
	}
	if err := s.repo.Create(ctx, location); err != nil {
		return domain.Location{}, err
	}
	return location, nil
}

// List returns the current tenant's locations sorted by name, at most
// MaxListedLocations of them.
func (s *Locations) List(ctx context.Context) ([]domain.Location, error) {
	tenantID, err := tenant.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	return s.repo.List(ctx, tenantID, MaxListedLocations)
}
