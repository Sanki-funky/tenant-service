# tenant-service

Šank tenants, locations, memberships and plan limits.

## Running

The service needs PostgreSQL. Start one in Docker, then apply the migrations and run the service:

```sh
docker run -d --name tenant-db -p 5436:5432 \
  -e POSTGRES_USER=tenant -e POSTGRES_PASSWORD=tenant -e POSTGRES_DB=tenant_db \
  postgres:19-alpine
go run ./cmd/api migrate
go run ./cmd/api
```

The container uses port `5436` on your machine, so it doesn't clash with a Postgres you may have
installed (`5432`) or with the catalog (`5433`), sales (`5434`) and inventory (`5435`) containers.
The default `DATABASE_URL` points at it. Stop it with `docker stop tenant-db` and start it again with
`docker start tenant-db`; the data stays until you `docker rm` it.

The server listens on port `8081` and logs JSON to stdout. Stop it with Ctrl+C: it finishes in-flight requests before exiting. A second Ctrl+C stops it immediately.

It also starts while the database is down: `/health/ready` then answers `503`, with the reason
in the log, and turns `200` as soon as the database is back.

## Docker

```sh
docker build -t tenant-service .
docker run --rm -p 8081:8081 tenant-service
```

Inside the container, `localhost` is the container itself. To reach the database container from
[Running](#running), put both on one Docker network and use the database container's name as the host:

```sh
docker network create sank-local
docker network connect sank-local tenant-db
docker run --rm -p 8081:8081 --network sank-local \
  -e DATABASE_URL='postgres://tenant:tenant@tenant-db:5432/tenant_db?sslmode=disable' \
  tenant-service
```

The image is built for your machine's architecture. The cluster runs on
`linux/amd64`, so build for that when the image is going there:

```sh
docker build --platform linux/amd64 -t tenant-service .
```

The final image is based on distroless and contains only the binary. It has
no shell, so use `kubectl logs` or `docker logs` instead of exec-ing into it.

## Kubernetes

The Helm chart is in [helm/](helm/). Its defaults in `values.yaml` work on a local
[kind](https://kind.sigs.k8s.io/) cluster. In the cloud, the dev and prod settings come from
`platform/deploy/environments/<env>/tenant-service.yaml`, and CI sets the image. See the platform
[deployment guide](https://github.com/Sanki-funky/platform/blob/main/docs/deployment.md).

To try it locally, run this in the workspace folder (the one that contains `tenant-service/`):

```sh
kind create cluster --name sank
docker build -t tenant-service:dev tenant-service
kind load docker-image tenant-service:dev --name sank
kind load docker-image postgres:19-alpine --name sank   # optional: saves pulling it inside kind
helm upgrade --install tenant tenant-service/helm -n sank --create-namespace --wait
helm test tenant -n sank --logs
kubectl -n sank port-forward svc/tenant 8081:8081
```

After changing the code, rebuild and load the image again, then restart the pods with
`kubectl -n sank rollout restart deploy/tenant`. The tag stays `dev`, so Helm alone doesn't see a change.
Remove the cluster with `kind delete cluster --name sank`.

The Service is called `tenant`, so other services in the same namespace reach it at
`http://tenant:8081`. On shutdown the pod first waits `preStopSleepSeconds` (5 s) so Kubernetes
can stop routing to it, then gets SIGTERM and finishes in-flight requests within `SHUTDOWN_TIMEOUT`.
`terminationGracePeriodSeconds` (30 s) must stay longer than both together.

### Database

The chart runs tenant's own Postgres next to it: a Deployment and a Service called `tenant-db`,
with a 1 GiB volume. The `tenant-db` Secret holds the password and the `DATABASE_URL` built from it.
The chart picks a random password on the first install and keeps it on upgrades, so no password is
in git.

Before the API starts, each pod runs `tenant-service migrate` as an initContainer called `migrate`.
It waits up to a minute for the database, applies the new migrations from [migrations/](migrations/)
and exits. When several pods start at once, a Postgres lock makes them take turns. If a migration
fails, the new pods don't start and the old ones keep serving.

```sh
kubectl -n sank logs deploy/tenant -c migrate                                # what migrate did
kubectl -n sank exec -it deploy/tenant-db -- psql -U tenant -d tenant_db     # look at the data
```

`helm uninstall` deletes the volume, and with it the data.

To use a database outside the cluster (such as Cloud SQL later), set `postgresql.enabled: false`,
create a Secret with a `DATABASE_URL` key by hand, and set `database.existingSecret` to its name.

## Configuration

Settings come from environment variables. Every one is optional and has a working default, so the service starts with none set. An invalid value stops the service at startup with an error naming the variable.

| Variable           | Default | Meaning                                                 |
| ------------------ | ------- | ------------------------------------------------------- |
| `PORT`             | `8081`  | HTTP port for the API, health checks and metrics        |
| `LOG_LEVEL`        | `info`  | Minimum log level: `debug`, `info`, `warn` or `error`   |
| `REQUEST_TIMEOUT`  | `5s`    | How long one API request may take, database calls included, before the client gets an error. Keep it below 10 s, the server's limit for writing a response |
| `SHUTDOWN_TIMEOUT` | `10s`   | How long in-flight requests get to finish after SIGTERM |
| `DATABASE_URL`     | `postgres://tenant:tenant@localhost:5436/tenant_db?sslmode=disable` | PostgreSQL connection URL. It holds the password, so it is never logged |

[.env.example](.env.example) lists them. For example:

```sh
PORT=9090 LOG_LEVEL=debug go run ./cmd/api
```

To add a setting, add a field to `Config` in [internal/config/config.go](internal/config/config.go) and one `read(...)` line in `FromLookup` (`readSecret(...)` if the value contains a password, so errors don't print it), then document it here and in `.env.example`. If it needs a value in Kubernetes, add it under `config:` in [helm/values.yaml](helm/values.yaml) too.

## Logs

The service writes JSON lines to stdout, so they show up wherever you run it:

```sh
cd tenant-service
LOG_LEVEL=debug go run ./cmd/api
```

Raw JSON is hard to read, so pipe it through `jq` to get pretty, colored output:

```sh
LOG_LEVEL=debug go run ./cmd/api | jq
```

To see only errors:

```sh
go run ./cmd/api | jq 'select(.level == "ERROR")'
```

## API

The REST API is described in [api/openapi.yaml](api/openapi.yaml) (OpenAPI 3.1). So far it has:

| Endpoint          | Purpose                                                                 |
| ----------------- | ----------------------------------------------------------------------- |
| `POST /tenants`   | Register a company with its first location: `{"name": "Kavarna Lilija", "plan": "standard", "location": {"name": "Center"}}`. Plans are `standard` and `premium`. |
| `GET /tenant`     | The caller's company                                                    |
| `POST /locations` | Add a location: `{"name": "Old town"}`                                  |
| `GET /locations`  | The company's locations, sorted by name: `{"items": [...]}`, at most 100 |

`POST /tenants` returns the new tenant's `id`. Every other API request, here and in the other
services, sends it in the `X-Tenant-ID` header. Without the header, or with an invalid one, the answer
is `400`; with a UUID that no company has, it's `404`. This is temporary: once Keycloak is in place,
the tenant comes from the login token. Until then anyone can call `POST /tenants`.

Location names are unique per company, ignoring case (`Center` and `center` clash, so the second gets
`409`). Company names aren't: two companies may share one, and rejecting the second would reveal that
the first uses Šank. So repeating `POST /tenants` creates another company.

```sh
T=$(curl -s -X POST http://localhost:8081/tenants \
  -d '{"name": "Kavarna Lilija", "plan": "standard", "location": {"name": "Center"}}' | jq -r .id)
curl -s http://localhost:8081/tenant -H "X-Tenant-ID: $T" | jq
curl -i -X POST http://localhost:8081/locations -H "X-Tenant-ID: $T" -d '{"name": "Old town"}'
curl -s http://localhost:8081/locations -H "X-Tenant-ID: $T" | jq
```

Errors use the problem details format (RFC 9457) with `Content-Type: application/problem+json`:

```json
{"title": "Conflict", "status": 409, "detail": "a location with this name already exists"}
```

## Health and metrics

| Endpoint            | Purpose                                                                                                                                                                   |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /health/live`  | `200` with an empty body while the process can answer HTTP. Never checks dependencies. Kubernetes liveness probe.                                                         |
| `GET /health/ready` | `200 {"status":"ok"}` when the service can take traffic, which means the database answers a ping. `503` with the names of the failing checks (the reasons are in the log), or `{"status":"shutting down"}` once shutdown starts. Kubernetes readiness probe. |
| `GET /metrics`      | Prometheus metrics: `http_requests_total` and `http_request_duration_seconds` per route, plus Go runtime and process metrics.                                             |

```sh
curl -i http://localhost:8081/health/live
curl -i http://localhost:8081/health/ready
curl http://localhost:8081/metrics
```

Every request is logged with its method, path, route, status and duration. Health and metrics requests are logged at `debug` level so probes don't flood the logs.

## Layout

```text
cmd/api/                    main: config, logger, wiring, signal handling, the migrate command
internal/config/            environment variables -> Config
internal/domain/            entities and business rules (Tenant, Plan, Location); no SQL or HTTP
internal/tenant/            the request's tenant in its context
internal/usecase/           operations (register, locations) and the repository interfaces they need
internal/adapters/postgres/ connection pool, migrations, the repository implementations (SQL)
internal/web/httpapi/       routes, tenant middleware, REST handlers, health, metrics, request logging, server lifecycle
api/openapi.yaml            the REST API contract
migrations/                 SQL migrations, embedded in the binary (see its README)
helm/                       Helm chart: Deployment, Service, Postgres, smoke test (helm test)
```

A request goes inward through the layers: the handler reads the JSON and calls the use case, the use
case reads the tenant from the context, applies the domain rules and calls the repository interface,
and the PostgreSQL adapter runs the SQL. See the platform
[development guide](https://github.com/Sanki-funky/platform/blob/main/docs/development.md).

## Tests

```sh
go test ./...
```

The database tests in `internal/adapters/postgres` need a real Postgres and are skipped without one.
With the container from [Running](#running) started:

```sh
TEST_DATABASE_URL=postgres://tenant:tenant@localhost:5436/tenant_db?sslmode=disable go test ./...
```

Each test creates its own empty database on that server and drops it at the end, so the data in
`tenant_db` is never touched.

## CI/CD

[.github/workflows/ci-cd.yml](.github/workflows/ci-cd.yml) runs on every pull request, on every push to `main` (a merged PR) and when started by hand. The whole plan is in `platform/docs/deployment.md`.

- **test:** `gofmt`, `go vet` and `go test -race`, with a Postgres service container for the database tests. It also lints and renders the Helm chart with its defaults and with the dev and prod values from the platform repo (`platform/deploy/environments/<env>/tenant-service.yaml`).
- **build:** builds the Docker image. On a PR the image is thrown away. On `main` it's pushed to Artifact Registry as `tenant-service:<commit SHA>`.
- **deploy-dev** (only on `main`): installs that image into namespace `dev` on GKE with `helm upgrade --install`, using `platform/deploy/environments/dev/tenant-service.yaml`, then runs `helm test`.
- **deploy-prod** (only when started by hand): **Actions → this workflow → Run workflow** on `main`. It deploys an image that's already in the registry to namespace `prod`, with the prod values. Leave `image_tag` empty to deploy the current commit, or give an older full commit SHA to roll back. The job waits until the other teammate approves it in the `prod` environment.

GitHub logs in to Google Cloud without stored keys (Workload Identity Federation). The IDs it needs are organization variables, set from the Terraform output in `platform/infra/terraform`.

Run the same checks locally before pushing, from the workspace folder:

```sh
cd tenant-service
test -z "$(gofmt -l .)" && go vet ./... && TEST_DATABASE_URL=postgres://tenant:tenant@localhost:5436/tenant_db?sslmode=disable go test -race ./...
helm lint helm --strict -f ../platform/deploy/environments/dev/tenant-service.yaml
```

Dependabot ([.github/dependabot.yml](.github/dependabot.yml)) opens weekly PRs that update the actions, Go modules and Docker base images.
