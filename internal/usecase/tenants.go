// Package usecase holds tenant-service's operations. They apply the domain
// rules and call the interfaces defined here, which the adapters implement.
// Every operation except Register reads the tenant from the context.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Sanki-funky/tenant-service/internal/domain"
	"github.com/Sanki-funky/tenant-service/internal/tenant"
)

// TenantRepository stores tenants. The PostgreSQL adapter implements it.
type TenantRepository interface {
	// Register saves a new tenant and its first location in one transaction:
	// afterwards either both exist or neither does.
	Register(ctx context.Context, company domain.Tenant, first domain.Location) error
	// Get returns the tenant, or domain.ErrTenantNotFound.
	Get(ctx context.Context, id uuid.UUID) (domain.Tenant, error)
}

// Tenants is the operations on companies.
type Tenants struct {
	repo  TenantRepository
	newID func() (uuid.UUID, error)
	now   func() time.Time
}

func NewTenants(repo TenantRepository) *Tenants {
	// UUIDv7 starts with a timestamp, so new rows land at the end of the
	// primary key index instead of at random places in it.
	return &Tenants{repo: repo, newID: uuid.NewV7, now: time.Now}
}

// RegisterTenant is the input for Register.
type RegisterTenant struct {
	Name         string
	Plan         string
	LocationName string
}

// Register creates a company together with its first location, because a
// company without one can't sell or count anything.
//
// It's the only operation that doesn't read a tenant from the context: the
// tenant doesn't exist yet, this is where its id comes from.
func (s *Tenants) Register(ctx context.Context, input RegisterTenant) (domain.Tenant, domain.Location, error) {
	tenantID, err := s.newID()
	if err != nil {
		return domain.Tenant{}, domain.Location{}, fmt.Errorf("generate id: %w", err)
	}
	locationID, err := s.newID()
	if err != nil {
		return domain.Tenant{}, domain.Location{}, fmt.Errorf("generate id: %w", err)
	}
	createdAt := timestamp(s.now)

	company, err := domain.NewTenant(tenantID, input.Name, input.Plan, createdAt)
	if err != nil {
		return domain.Tenant{}, domain.Location{}, err
	}
	first, err := domain.NewLocation(locationID, tenantID, input.LocationName, createdAt)
	if err != nil {
		// Both have a name, so say which one is wrong: "location.name".
		var invalid *domain.ValidationError
		if errors.As(err, &invalid) {
			err = &domain.ValidationError{Field: "location." + invalid.Field, Message: invalid.Message}
		}
		return domain.Tenant{}, domain.Location{}, err
	}

	if err := s.repo.Register(ctx, company, first); err != nil {
		return domain.Tenant{}, domain.Location{}, err
	}
	return company, first, nil
}

// Current returns the current tenant.
func (s *Tenants) Current(ctx context.Context) (domain.Tenant, error) {
	tenantID, err := tenant.FromContext(ctx)
	if err != nil {
		return domain.Tenant{}, err
	}
	return s.repo.Get(ctx, tenantID)
}

// timestamp is the current time as Postgres stores it: in UTC and in whole
// microseconds. The returned entity then equals the stored one.
func timestamp(now func() time.Time) time.Time {
	return now().UTC().Truncate(time.Microsecond)
}
