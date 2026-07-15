# Atlas architecture

## Control plane vs data plane

```text
 ┌─────────────┐         gRPC          ┌──────────────────┐
 │ Python SDK  │ ─────────────────────▶│   Coordinator    │
 └─────────────┘                       │  JobService      │
                                       │  WorkerService   │
                                       └────────┬─────────┘
                                                │
                         ┌──────────────────────┼──────────────────────┐
                         ▼                      ▼                      ▼
                   PostgreSQL              Scheduler              (MinIO P3)
                   jobs/tasks/workers     priority + FIFO
                                                │
                         ┌──────────────────────┘
                         ▼
                  ┌──────────────┐     fork+exec      ┌─────────────────┐
                  │ C++ Worker   │ ──────────────────▶│ atlas_executor  │
                  │ (per node)   │◀──── status/out ───│ (Python child)  │
                  └──────────────┘                    └─────────────────┘
```

## Why this split?

| Component | Language | Why |
|-----------|----------|-----|
| Coordinator | Go | Fast concurrency model, mature gRPC, easy Postgres |
| Worker | C++20 | Tight process control, low overhead on every node |
| Executor | Python | Matches researcher code; isolated from the worker |
| SDK | Python | The interface researchers already live in |

gRPC keeps the SDK, coordinator, and worker on one contract (`proto/`).

## Scheduling (Phase 1)

Policy: **higher job priority first**, then **FIFO by task creation time**.

A worker only receives a task if free CPU / memory / GPU cover the job's
`ResourceReq`. Dequeue is atomic:

- Postgres: `FOR UPDATE SKIP LOCKED`
- Memory store: mutex + same ordering

This is intentionally simple. Fairness (DRF), bin-packing, and GPU topology
land after the lease/retry machinery is proven.

## Leases

When a task is assigned it gets a `lease_id` and `lease_deadline`. Completing a
task requires presenting the lease. Phase 2 runs a reclaim loop for expired
leases so dead workers do not strand work forever.

## Execution isolation

The worker never `dlopen`s or embeds user code. It:

1. Writes payload + params to a temp directory
2. `fork` + `execlp(python, atlas_executor.py, ...)`
3. Reads a JSON status sidecar + pickle result envelope
4. Reports success/failure to the coordinator

Killing the child cancels that task without taking down the worker process.

## Persistence

Phase 1 supports:

- **PostgreSQL** for multi-process durability (Compose default)
- **In-memory** store when `ATLAS_DB_DSN` is unset (unit tests / smoke)

## Non-goals (yet)

- Kubernetes
- Multi-tenant auth
- Autoscaling
- Streaming results
- Distributed aggregation trees

Each is deferred until the base loop is boringly reliable.
