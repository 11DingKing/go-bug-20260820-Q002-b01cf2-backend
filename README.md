# SkillFlow

SkillFlow is a pure Go backend for orchestrating shared advanced-manufacturing training units during concentrated recruitment and qualification programs. Enterprise coordinators, training organizers, equipment custodians, field assessors, safety supervisors, and recovery administrators coordinate plans without double-booking equipment or losing recovery state.

## Business workflow

A cohort progresses through intake, plan publication, resource locking, execution, safety handling, assessment, qualification release, and archive or cancellation. Plans can contain dependent and parallel steps. Resource windows use optimistic versions and durable reservations so concurrent lock attempts produce one winner. Cancellation releases the window atomically; interruptions retain completed evidence and create compensation actions for the remaining steps.

The platform persists cohorts, step definitions, execution operations, equipment units, windows, reservations, safety incidents, compensation actions, assessment records, release decisions, callbacks, permanent failures, and audit records in SQLite and evidence shards. Startup migration and recovery resume expired leases, pending retries, and unfinished operations.

## Architecture

- `cmd/server`: HTTP API plus background workers.
- `cmd/scheduler`: independent scheduling and lease-recovery process.
- `cmd/executor`: operation executor.
- `cmd/migrate`: explicit migration runner.
- `internal/resource`: equipment state, window locking, compensation, assessment, and release.
- `internal/service`: cohort intake, scheduling, execution, incident handling, retries, and restart recovery.
- `internal/store/sqlite`: transactional repositories and schema migrations.
- `internal/store/shard`: durable evidence shards with checksums and recovery.
- `internal/deadletter` and `internal/retry`: bounded backoff and permanent failure handling.
- `internal/worker`: timeout reclaim, callback retry, and rescheduling loops.

This repository is backend-only and contains no frontend runtime or source tree.

## Run locally

```bash
go mod download
go run ./cmd/server -config config/config.yaml
```

The default API address is `http://localhost:55035`. Other processes can be run separately:

```bash
go run ./cmd/scheduler -config config/config.yaml
go run ./cmd/executor -config config/config.yaml -id executor-1
go run ./cmd/migrate -config config/config.yaml
```

## Roles

Resource endpoints use:

- `X-Actor-ID`
- `X-Actor-Role`
- `X-Actor-Organization`

Roles are `enterprise_coordinator`, `training_organizer`, `equipment_custodian`, `field_assessor`, `safety_supervisor`, and `recovery_admin`.

## API surface

Cohorts and operations:

- `POST /api/cohorts`, `GET /api/cohorts`, `GET /api/cohorts/{id}`
- `GET /api/operations`, `POST /api/operations/claim`, `POST /api/operations/{id}/complete`
- `GET /api/incident`, `POST /api/incident/{id}/rerecovery`
- `GET /api/qualification`, `GET /api/audit`, `GET /api/deadletters`

Resources and qualification:

- `POST /api/resources`, `PATCH /api/resources/{id}/state`
- `POST /api/resource-windows`, `GET /api/resource-windows`
- `POST /api/resource-windows/{id}/lock`
- `POST /api/reservations/{id}/cancel`
- `POST /api/compensations`
- `POST /api/assessments`
- `POST /api/releases`

Example resource registration:

```bash
curl -X POST http://localhost:55035/api/resources \
  -H 'Content-Type: application/json' \
  -H 'X-Actor-ID: custodian-01' \
  -H 'X-Actor-Role: equipment_custodian' \
  -H 'X-Actor-Organization: plant-a' \
  -d '{"name":"automation-cell-7","facility_code":"plant-a","capability_tags":"plc,vision","capacity":12,"supervisor_capacity":2}'
```

## Reliability

SQLite uses WAL mode, foreign keys, a busy timeout, serializable resource locks, and version-checked updates. Background retries have maximum attempts, exponential backoff, and permanent failure records. `/readyz` probes the database rather than returning a static response. Tests use temporary directories and cover concurrent window locking, transaction rollback, duplicate intake, illegal transitions, timeout recovery, and restart continuation.

## Verification

```bash
gofmt -w .
go mod tidy
go mod verify
go vet ./...
go build ./...
go test -timeout=300s -count=1 ./...
go test -race -timeout=420s -count=1 ./...
```

For `linux/amd64` and `linux/arm64` evaluation builds, see [eval_README.md](eval_README.md).

