-- +goose Up
-- A tenant is one customer company using Šank. Its id is the tenant_id that
-- every other service stores with its data.
CREATE TABLE tenants (
    id         UUID PRIMARY KEY,
    -- Not unique on purpose: two companies may share a name, and rejecting the
    -- second one would reveal that the first uses Šank.
    name       TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    plan       TEXT NOT NULL CHECK (plan IN ('standard', 'premium')),
    created_at TIMESTAMPTZ NOT NULL
);

-- A location is one bar or café of a tenant. Other services store its id with
-- sales and stock.
CREATE TABLE locations (
    id         UUID PRIMARY KEY,
    -- Tenants live in this same database, so unlike in the other services this
    -- can be a foreign key: a location can't belong to a company that doesn't exist.
    tenant_id  UUID NOT NULL REFERENCES tenants (id),
    name       TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    created_at TIMESTAMPTZ NOT NULL
);

-- One name per tenant, ignoring case ("Center" and "center" clash). Because
-- tenant_id comes first, this index also serves every "WHERE tenant_id = ..."
-- query, so tenant_id needs no index of its own.
CREATE UNIQUE INDEX locations_tenant_name_key ON locations (tenant_id, lower(name));

-- +goose Down
DROP TABLE locations;
DROP TABLE tenants;
