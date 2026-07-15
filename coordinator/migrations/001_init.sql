-- Atlas Phase 1 schema
-- Correctness over cleverness: explicit FKs, check constraints, and
-- timestamps so we can reason about leases and recovery in Phase 2.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS workers (
    id              TEXT PRIMARY KEY,
    hostname        TEXT NOT NULL DEFAULT '',
    cpu             INT  NOT NULL,
    memory_bytes    BIGINT NOT NULL,
    gpu             INT  NOT NULL DEFAULT 0,
    architecture    TEXT NOT NULL DEFAULT '',
    labels          TEXT[] NOT NULL DEFAULT '{}',
    free_cpu        INT  NOT NULL,
    free_memory_bytes BIGINT NOT NULL,
    free_gpu        INT  NOT NULL DEFAULT 0,
    last_heartbeat  TIMESTAMPTZ NOT NULL DEFAULT now(),
    registered_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    status          TEXT NOT NULL DEFAULT 'alive'
        CHECK (status IN ('alive', 'dead', 'draining'))
);

CREATE TABLE IF NOT EXISTS jobs (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    state           TEXT NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
    cpu             INT  NOT NULL,
    memory_bytes    BIGINT NOT NULL,
    gpu             INT  NOT NULL DEFAULT 0,
    priority        INT  NOT NULL DEFAULT 0,
    runtime         TEXT NOT NULL DEFAULT 'python',
    payload_blob    BYTEA NOT NULL,
    entrypoint      TEXT NOT NULL DEFAULT '',
    total_tasks     INT  NOT NULL DEFAULT 0,
    completed_tasks INT  NOT NULL DEFAULT 0,
    failed_tasks    INT  NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tasks (
    id              TEXT PRIMARY KEY,
    job_id          TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    task_key        TEXT NOT NULL DEFAULT '',
    state           TEXT NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending', 'assigned', 'running', 'succeeded', 'failed', 'cancelled')),
    attempt         INT  NOT NULL DEFAULT 0,
    worker_id       TEXT REFERENCES workers(id) ON DELETE SET NULL,
    lease_id        TEXT,
    lease_deadline  TIMESTAMPTZ,
    params          BYTEA NOT NULL DEFAULT '\x',
    result_success  BOOLEAN,
    result_output   BYTEA,
    result_error    TEXT,
    runtime_ms      BIGINT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_tasks_job_id ON tasks(job_id);
CREATE INDEX IF NOT EXISTS idx_tasks_state ON tasks(state);
-- Scheduler dequeue: pending tasks ordered by job priority then creation.
CREATE INDEX IF NOT EXISTS idx_tasks_sched
    ON tasks(state, created_at)
    WHERE state = 'pending';
CREATE INDEX IF NOT EXISTS idx_workers_alive ON workers(status) WHERE status = 'alive';
