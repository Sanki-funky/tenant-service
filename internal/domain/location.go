package domain

import (
	"time"

	"github.com/google/uuid"
)

// Location is one bar or café. It belongs to one tenant.
type Location struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Name      string
	CreatedAt time.Time
}

// NewLocation checks the input and builds a location.
func NewLocation(id, tenantID uuid.UUID, name string, createdAt time.Time) (Location, error) {
	name, err := cleanName(name)
	if err != nil {
		return Location{}, err
	}
	return Location{ID: id, TenantID: tenantID, Name: name, CreatedAt: createdAt}, nil
}
