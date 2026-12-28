// Package httpapi is the HTTP edge of the service: routing, health checks,
// metrics, request logging, the tenant middleware, the REST handlers and the
// server lifecycle.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Sanki-funky/tenant-service/internal/usecase"
)

// NewRouter registers every route and wraps them in logging and metrics. An
// API request is cancelled after requestTimeout.
func NewRouter(
	logger *slog.Logger,
	readiness *Readiness,
	metrics *Metrics,
	tenants *usecase.Tenants,
	locations *usecase.Locations,
	requestTimeout time.Duration,
) http.Handler {
	mux := http.NewServeMux()

	// Health and metrics don't belong to a tenant.
	mux.HandleFunc("GET /health/live", Live)
	mux.Handle("GET /health/ready", readiness)
	mux.Handle("GET /metrics", metrics.Handler())

	tenantAPI := tenantHandlers{tenants: tenants, logger: logger}
	locationAPI := locationHandlers{locations: locations, logger: logger}

	// Every API route gets a deadline. It wraps each route rather than the
	// whole mux, so the request log and metrics still see the matched route
	// pattern.
	api := func(pattern string, handler http.Handler) {
		mux.Handle(pattern, withDeadline(requestTimeout, handler))
	}

	// The one API route without requireTenant: it creates the tenant, so the
	// caller can't have one yet. Until Keycloak is in place, anyone can call it.
	api("POST /tenants", http.HandlerFunc(tenantAPI.register))

	// Every other API route goes through requireTenant.
	api("GET /tenant", requireTenant(http.HandlerFunc(tenantAPI.current)))
	api("POST /locations", requireTenant(http.HandlerFunc(locationAPI.create)))
	api("GET /locations", requireTenant(http.HandlerFunc(locationAPI.list)))

	return Instrument(mux, logger, metrics)
}
