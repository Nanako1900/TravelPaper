# TravelPaper backend

## Local development

Requirements are Go 1.26 and Docker. Copy `.env.example` to `.env` and adjust values if needed. Then run the database and migrations from this directory.

```sh
cp .env.example .env
make db-up
set -a; . ./.env; set +a
make migrate
make run
```

The service listens on `http://localhost:8080`. `GET /api/v1/healthz` checks that the process is alive. `GET /api/v1/readyz` checks the database connection.

## Checks

```sh
make vet
make lint
make test
make test-integration
make openapi-lint
```

The B0 service only exposes health and readiness endpoints. Business endpoints arrive in later milestones.
