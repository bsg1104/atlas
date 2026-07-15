package scheduler_test

import (
	"context"
	"testing"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/model"
	"github.com/atlas-compute/atlas/coordinator/internal/scheduler"
	"github.com/atlas-compute/atlas/coordinator/internal/store"
	"github.com/stretchr/testify/require"
)

func TestAssignPriorityThenFIFO(t *testing.T) {
	st := store.NewMemory()
	sched := scheduler.New(st, time.Second)
	ctx := context.Background()
	now := time.Now().UTC()

	low := &model.Job{
		ID: "job-low", Name: "low", State: model.JobPending,
		Resources: model.Resources{CPU: 1, MemoryBytes: 1 << 20},
		Priority: 0, Runtime: "python", PayloadBlob: []byte("fn"),
		TotalTasks: 1, CreatedAt: now, UpdatedAt: now,
	}
	high := &model.Job{
		ID: "job-high", Name: "high", State: model.JobPending,
		Resources: model.Resources{CPU: 1, MemoryBytes: 1 << 20},
		Priority: 10, Runtime: "python", PayloadBlob: []byte("fn"),
		TotalTasks: 1, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, st.CreateJob(ctx, low, []model.Task{{
		ID: "t-low", JobID: low.ID, State: model.TaskPending, CreatedAt: now, UpdatedAt: now,
	}}))
	require.NoError(t, st.CreateJob(ctx, high, []model.Task{{
		ID: "t-high", JobID: high.ID, State: model.TaskPending, CreatedAt: now.Add(time.Second), UpdatedAt: now,
	}}))

	require.NoError(t, st.UpsertWorker(ctx, &model.Worker{
		ID: "w1", CPU: 4, MemoryBytes: 1 << 30, FreeCPU: 4, FreeMemoryBytes: 1 << 30, Status: "alive",
	}))

	tasks, err := sched.Assign(ctx, "w1", model.Resources{CPU: 4, MemoryBytes: 1 << 30}, 1)
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.Equal(t, "t-high", tasks[0].ID)
}

func TestAssignRespectsCapacity(t *testing.T) {
	st := store.NewMemory()
	sched := scheduler.New(st, time.Second)
	ctx := context.Background()
	now := time.Now().UTC()

	job := &model.Job{
		ID: "job", Name: "big", State: model.JobPending,
		Resources: model.Resources{CPU: 8, MemoryBytes: 1 << 30},
		Runtime: "python", PayloadBlob: []byte("fn"),
		TotalTasks: 1, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, st.CreateJob(ctx, job, []model.Task{{
		ID: "t1", JobID: job.ID, State: model.TaskPending, CreatedAt: now, UpdatedAt: now,
	}}))

	tasks, err := sched.Assign(ctx, "w1", model.Resources{CPU: 2, MemoryBytes: 1 << 30}, 1)
	require.NoError(t, err)
	require.Empty(t, tasks)
}

func TestLeaseReclaim(t *testing.T) {
	st := store.NewMemory()
	sched := scheduler.New(st, 50*time.Millisecond)
	ctx := context.Background()
	now := time.Now().UTC()

	job := &model.Job{
		ID: "job", Name: "j", State: model.JobPending,
		Resources: model.Resources{CPU: 1, MemoryBytes: 1 << 20},
		Runtime: "python", PayloadBlob: []byte("fn"),
		TotalTasks: 1, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, st.CreateJob(ctx, job, []model.Task{{
		ID: "t1", JobID: job.ID, State: model.TaskPending, CreatedAt: now, UpdatedAt: now,
	}}))

	tasks, err := sched.Assign(ctx, "w1", model.Resources{CPU: 4, MemoryBytes: 1 << 30}, 1)
	require.NoError(t, err)
	require.Len(t, tasks, 1)

	n, err := st.ReclaimExpiredLeases(ctx, time.Now().UTC().Add(time.Second))
	require.NoError(t, err)
	require.Equal(t, int64(1), n)

	tasks, err = sched.Assign(ctx, "w2", model.Resources{CPU: 4, MemoryBytes: 1 << 30}, 1)
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	require.Equal(t, int32(2), tasks[0].Attempt)
}
