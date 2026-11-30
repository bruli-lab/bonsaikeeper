# bonsaiKeeper

bonsaiKeeper is a web application to manage a bonsai collection: the trees and their species, the products used on them, recurring care plans, and the history of everything done to each tree, with photos of its evolution.

It is being built in phases. This version contains the foundations: the web skeleton in Catalan and English, PostgreSQL with migrations, health checks, observability and deployment.

## Features

- Server-rendered web with `html/template` and Bootstrap 5.3, designed for the phone first, with light and dark themes that follow the system.
- Interface in Catalan and English. The language comes from the `locale` cookie, then from the browser `Accept-Language`, then `DEFAULT_LOCALE`. Both catalogs must have the same keys, or the app does not start.
- PostgreSQL with embedded SQL migrations, applied on startup.
- Static files embedded in the binary, with content-hashed URLs and long-lived cache.
- Security headers (CSP, `nosniff`, `DENY` framing) and cross-origin protection for every form.
- OpenTelemetry traces for every request, and JSON logs.
- `GET /healthz` (liveness) and `GET /readyz` (the database answers).

## Architecture

Hexagonal architecture with DDD, CQS and an internal event bus, built on [go-core](https://github.com/bruli-lab/go-core). The domain and application layers arrive with the first features.

| Package | Responsibility |
|---|---|
| `internal/config` | Environment configuration, validated at startup. |
| `internal/infra/postgres` | Connection pool and embedded migrations (`migrations/`). |
| `internal/infra/web` | HTTP handler: pages, static files, health checks, language switch and security headers. Templates in `views/`, assets in `static/`. |
| `internal/infra/web/i18n` | Translation catalogs (`locales/*.json`) and language negotiation. |
| `internal/infra/tracing` | OpenTelemetry setup. |
| `cmd/bonsai-keeper` | Composition root. |

## Requirements

- Go 1.27.4 or later
- [Task](https://taskfile.dev)
- Docker, for the local environment and the infra and functional tests

## Configuration

All configuration comes from environment variables.

| Variable | Required | Default | Description |
|---|---|---|---|
| `SERVER_HOST` | yes | | Address of the web server, e.g. `:8080` |
| `LOG_LEVEL` | yes | | `debug`, `info`, `warn` or `error` |
| `DB_HOST` | yes | | PostgreSQL host |
| `DB_PORT` | no | `5432` | PostgreSQL port |
| `DB_NAME` | yes | | Database name |
| `DB_USER` | yes | | Database user |
| `DB_PASSWORD` | yes | | Database password |
| `DB_SSLMODE` | no | `disable` | `disable`, `allow`, `prefer`, `require`, `verify-ca` or `verify-full` |
| `DEFAULT_LOCALE` | no | `ca` | Language used when neither the cookie nor the browser asks for a supported one |
| `COOKIE_SECURE` | no | `true` | Send cookies only over HTTPS. Set it to `false` for local HTTP |
| `SHUTDOWN_TIMEOUT` | no | `10s` | Grace period to finish requests on shutdown |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | no | | OpenTelemetry collector endpoint (standard `OTEL_*` variables apply) |

## Running locally

The whole stack in containers, with [air](https://github.com/air-verse/air) rebuilding the app on every change:

```bash
task docker-up
```

Or only PostgreSQL and Grafana LGTM in containers, and the app with `go run`:

```bash
cp .env.example .env
```

```bash
task run
```

The app is at http://localhost:8095, PostgreSQL at `localhost:5442` and Grafana at http://localhost:3004.

## Development

| Task | Description |
|---|---|
| `task test` | Unit tests with race detector and coverage |
| `task test-infra` | Infrastructure tests against PostgreSQL in testcontainers (Docker) |
| `task test-functional` | Builds the app and runs it end to end against PostgreSQL (Docker) |
| `task coverage` | Opens the coverage report |
| `task generate` | Regenerates the moq mocks |
| `task fmt` / `task fmt-check` | Formats with gofumpt / fails if something is not formatted |
| `task lint` | golangci-lint |
| `task security` | govulncheck |
| `task check` | fmt, lint, security and unit tests |
| `task docker-up` / `task docker-down` / `task docker-logs` | Local stack with Docker Compose |

### Translations

Every text of the interface is a key in `internal/infra/web/i18n/locales/ca.json` and `en.json`. Templates read them with `{{.T "key"}}`. A new key must be added to both files.

### Migrations

Migrations are SQL files in `internal/infra/postgres/migrations`, named `<timestamp>_<name>.up.sql` and `.down.sql`. They are embedded in the binary and applied on startup. An applied migration is never edited: add a new one.

## CI/CD

The GitHub Actions workflow runs on every pull request and on every push to `main`:

1. Format check and lint, unit tests, infra and functional tests, govulncheck and a Trivy scan of the repository.
2. On `main`, [semantic-release](https://semantic-release.gitbook.io) creates the version from the Conventional Commits.
3. The `arm64` image is built, scanned with Trivy and pushed to `ghcr.io/bruli-lab/bonsaikeeper`.
4. `manifests/deployment.yaml` is updated with the new tag, and ArgoCD deploys it to the cluster.

## Deployment

`manifests/` contains the Kustomize manifests: namespace, deployment, a `ClusterIP` service for the Cloudflare tunnel, and ExternalSecrets for the database credentials and the registry. The app uses the cluster PostgreSQL. The container runs as a non-root user on a distroless image with a read-only root filesystem.

## License

See [LICENSE](LICENSE).
