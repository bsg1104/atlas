# ADR 0002 — Process isolation for user code

## Status

Accepted (Phase 1)

## Context

Running researcher code inside the long-lived worker process couples failures,
leaks memory/GPU contexts, and complicates language choice.

## Decision

The C++ worker only orchestrates I/O and RPCs. User callables execute in a
fresh Python process (`executor/atlas_executor.py`) via `fork` + `exec`.

## Consequences

- Worker survives task crashes / `sys.exit`.
- Per-task startup cost (~tens of ms) — acceptable until profiling says otherwise.
- Native (C++/CUDA) runtimes can be added later as alternate executors without
  changing the coordinator contract (`TaskPayload.runtime`).
