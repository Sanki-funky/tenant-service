package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Sanki-funky/tenant-service/internal/domain"
)

// TenantRepository implements usecase.TenantRepository. In the tenants table
// the row's own id is the tenant id, so that's what its queries filter by.
type TenantRepository struct {
	pool *pgxpool.Pool
}

func NewTenantRepository(pool *pgxpool.Pool) *TenantRepository {
	return &TenantRepository{pool: pool}
}

// Register saves the tenant and its first location in one transaction. If
// anything fails in between, neither is saved, so there's never a company
// without a location.
func (r *TenantRepository) Register(ctx context.Context, company domain.Tenant, first domain.Location) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit

	// The tenant goes first: the location's foreign key points at it.
	_, err = tx.Exec(ctx,
		`INSERT INTO tenants (id, name, plan, created_at) VALUES ($1, $2, $3, $4)`,
		company.ID, company.Name, string(company.Plan), company.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert tenant: %w", err)
	}
	if err := insertLocation(ctx, tx, first); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (r *TenantRepository) Get(ctx context.Context, id uuid.UUID) (domain.Tenant, error) {
	var company domain.Tenant
	var plan string
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, plan, created_at FROM tenants WHERE id = $1`, id).
		Scan(&company.ID, &company.Name, &plan, &company.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tenant{}, domain.ErrTenantNotFound
	}
	if err != nil {
		return domain.Tenant{}, fmt.Errorf("get tenant: %w", err)
	}
	company.Plan = domain.Plan(plan)
	company.CreatedAt = company.CreatedAt.UTC()
	return company, nil
}
