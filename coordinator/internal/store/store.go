// Package store is the persistence boundary for the coordinator.
package store

import (
	"context"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/model"
)

// Store is implemented by Postgres today. Tests may use a fake.
// Methods that mutate scheduling state must be concurrency-safe.
type Store interface {
	CreateJob(ctx context.Context, job *model.Job, tasks []model.Task) error
	GetJob(ctx context.Context, id string) (*model.Job, error)
	UpdateJobState(ctx context.Context, id string, state model.JobState) error
	IncrementJobCounters(ctx context.Context, jobID string, completed, failed int32) error

	ListTasks(ctx context.Context, jobID string, state model.TaskState, limit, offset int) ([]model.Task, int, error)
	GetTask(ctx context.Context, id string) (*model.Task, error)
	GetTaskResults(ctx context.Context, jobID string, includeFailed bool) ([]model.Task, bool, error)
	CancelJobTasks(ctx context.Context, jobID string) error

	// DequeuePending finds a pending task whose resources fit the worker and
	// atomically transitions it to assigned with a lease. Returns nil if none.
	DequeuePending(ctx context.Context, workerID string, free model.Resources, leaseID string, leaseTTL time.Duration) (*model.Task, error)
	MarkTaskRunning(ctx context.Context, taskID, workerID, leaseID string) (bool, error)
	CompleteTask(ctx context.Context, taskID, workerID, leaseID string, result model.TaskResult) (bool, error)

	UpsertWorker(ctx context.Context, w *model.Worker) error
	GetWorker(ctx context.Context, id string) (*model.Worker, error)
	Heartbeat(ctx context.Context, workerID string, free model.Resources, running []string) error
	ListAliveWorkers(ctx context.Context) ([]model.Worker, error)

	// ReclaimExpiredLeases returns expired assigned/running tasks to pending.
	// Phase 2 wires this on a timer; Phase 1 exposes it for tests.
	ReclaimExpiredLeases(ctx context.Context, now time.Time) (int64, error)
}
