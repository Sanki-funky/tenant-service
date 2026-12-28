package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Sanki-funky/tenant-service/internal/domain"
)

// Postgres' error codes for a missing referenced row and a duplicate key.
const (
	foreignKeyViolation = "23503"
	uniqueViolation     = "23505"
)

// LocationRepository implements usecase.LocationRepository. Every query
// filters by tenant_id.
type LocationRepository struct {
	pool *pgxpool.Pool
}

func NewLocationRepository(pool *pgxpool.Pool) *LocationRepository {
	return &LocationRepository{pool: pool}
}

func (r *LocationRepository) Create(ctx context.Context, location domain.Location) error {
	return insertLocation(ctx, r.pool, location)
}

// executor is what the pool and a transaction have in common, so
// insertLocation works alone and as a part of Register.
type executor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func insertLocation(ctx context.Context, db executor, location domain.Location) error {
	_, err := db.Exec(ctx,
		`INSERT INTO locations (id, tenant_id, name, created_at) VALUES ($1, $2, $3, $4)`,
		location.ID, location.TenantID, location.Name, location.CreatedAt)

	// The database decides whether the name is free and the tenant exists.
	// Checking with a SELECT first would let two requests at the same time
	// both pass the check.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == uniqueViolation && pgErr.ConstraintName == "locations_tenant_name_key":
			return domain.ErrLocationNameTaken
		case pgErr.Code == foreignKeyViolation:
			return domain.ErrTenantNotFound
		}
	}
	if err != nil {
		return fmt.Errorf("insert location: %w", err)
	}
	return nil
}

func (r *LocationRepository) List(ctx context.Context, tenantID uuid.UUID, limit int) ([]domain.Location, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, tenant_id, name, created_at
		 FROM locations
		 WHERE tenant_id = $1
		 ORDER BY lower(name), id
		 LIMIT $2`,
		tenantID, limit)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	locations, err := pgx.CollectRows(rows, scanLocation)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	if len(locations) > 0 {
		return locations, nil
	}

	// Nothing found: is it a tenant without locations, or no tenant at all?
	var exists bool
	err = r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tenants WHERE id = $1)`, tenantID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("check tenant: %w", err)
	}
	if !exists {
		return nil, domain.ErrTenantNotFound
	}
	return nil, nil
}

func scanLocation(row pgx.CollectableRow) (domain.Location, error) {
	var location domain.Location
	err := row.Scan(&location.ID, &location.TenantID, &location.Name, &location.CreatedAt)
	location.CreatedAt = location.CreatedAt.UTC()
	return location, err
}
