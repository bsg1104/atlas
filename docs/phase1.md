# Phase 1 — foundation

## Goal

Prove a correct **submit → schedule → execute → collect** path with real
service boundaries.

## Delivered

- [x] Repository layout, Makefile, Compose skeleton
- [x] gRPC API (`JobService`, `WorkerService`)
- [x] Go coordinator with Postgres + in-memory stores
- [x] Priority + FIFO resource-aware scheduler
- [x] C++20 worker with process-isolated Python executor
- [x] Python SDK (`@experiment`, `.submit`, `Run.wait`)
- [x] Unit tests for scheduler + API round-trip + executor

## Sequence

```mermaid
sequenceDiagram
  participant SDK
  participant Coord as Coordinator
  participant Sched as Scheduler
  participant W as Worker
  participant Exec as Executor

  W->>Coord: Register(capabilities)
  SDK->>Coord: SubmitJob(payload, N tasks)
  W->>Coord: Heartbeat(free capacity)
  W->>Coord: PollTask
  Coord->>Sched: Assign(free)
  Sched-->>Coord: task + lease
  Coord-->>W: AssignedTask
  W->>Coord: ReportTaskStart
  W->>Exec: fork/exec payload+params
  Exec-->>W: result pickle + status json
  W->>Coord: ReportTaskComplete
  SDK->>Coord: GetTaskResults (poll)
  Coord-->>SDK: outputs / complete
```

## Acceptance checks

1. Submit a 10-task job; all succeed; `run.wait()` returns 10 values.
2. Task requesting more CPU than any worker stays pending.
3. Higher-priority job is assigned before a lower-priority one.
4. Coordinator API tests pass without Postgres (memory store).
5. Worker can be killed mid-task without crashing the parent process model
   (child dies; Phase 2 reclaims the lease).

## Explicitly out of scope

Retries, automatic lease reclaim daemon, datasets, checkpoints, dashboard,
Prometheus, fair-share scheduling.

## Next (Phase 2)

- Heartbeat TTL → mark workers dead
- Background lease reclaim
- Configurable retry policy with backoff
- Failure injection tests (kill -9 worker during run)
