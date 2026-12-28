# Migrations

SQL files that change tenant-service's database schema, applied in version order by
[goose](https://github.com/pressly/goose). They are embedded in the binary, and
`tenant-service migrate` applies the ones the database doesn't have yet:

```sh
go run ./cmd/api migrate
```

## Adding one

Name the file `<version>_<what it does>.sql`, with the next free five-digit version, for example
`00002_create_memberships.sql`. Each file has an up part and a down part that undoes it.
[00001_create_tenants.sql](00001_create_tenants.sql) is a real example. The tests apply every
migration, roll them all back and apply them again, so a broken down part fails.

Rules:

- **Never edit a migration that is on `main`.** dev and prod have already applied it and won't run
  it again. Add a new one instead.
- **Every table except `tenants` gets `tenant_id UUID NOT NULL REFERENCES tenants (id)`** with an
  index. This is the one service where it's a foreign key, because the tenants live here.
- **Keep changes backward-compatible.** During a rollout, old pods keep running against the new
  schema. To rename or drop a column: add the new one, deploy code that uses it, and drop the old
  one in a later migration.
- Each file runs in a transaction, so a failed migration leaves nothing half-applied.
