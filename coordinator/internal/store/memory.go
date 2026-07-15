package store

import (
	"context"
	"sync"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/model"
)

// Memory is an in-process Store used by unit tests and single-node demos.
// Not safe for production durability — PostgreSQL is the source of truth.
type Memory struct {
	mu      sync.Mutex
	jobs    map[string]*model.Job
	tasks   map[string]*model.Task
	workers map[string]*model.Worker
	order   []string // pending task ids in submission order
}

func NewMemory() *Memory {
	return &Memory{
		jobs:    map[string]*model.Job{},
		tasks:   map[string]*model.Task{},
		workers: map[string]*model.Worker{},
	}
}

func (m *Memory) CreateJob(_ context.Context, job *model.Job, tasks []model.Task) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	jc := *job
	m.jobs[job.ID] = &jc
	for _, t := range tasks {
		tc := t
		tc.Resources = job.Resources
		tc.Priority = job.Priority
		tc.Payload = append([]byte(nil), job.PayloadBlob...)
		tc.Runtime = job.Runtime
		tc.Entrypoint = job.Entrypoint
		m.tasks[t.ID] = &tc
		m.order = append(m.order, t.ID)
	}
	return nil
}

func (m *Memory) GetJob(_ context.Context, id string) (*model.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *j
	return &cp, nil
}

func (m *Memory) UpdateJobState(_ context.Context, id string, state model.JobState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	j.State = state
	j.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *Memory) IncrementJobCounters(_ context.Context, jobID string, completed, failed int32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bumpJobLocked(jobID, completed, failed)
}

func (m *Memory) bumpJobLocked(jobID string, completed, failed int32) error {
	j, ok := m.jobs[jobID]
	if !ok {
		return ErrNotFound
	}
	j.CompletedTasks += completed
	j.FailedTasks += failed
	j.UpdatedAt = time.Now().UTC()
	if j.CompletedTasks+j.FailedTasks >= j.TotalTasks {
		if j.FailedTasks > 0 {
			j.State = model.JobFailed
		} else {
			j.State = model.JobSucceeded
		}
	} else if j.State == model.JobPending {
		j.State = model.JobRunning
	}
	return nil
}

func (m *Memory) ListTasks(_ context.Context, jobID string, state model.TaskState, limit, offset int) ([]model.Task, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []model.Task
	for _, id := range m.order {
		t := m.tasks[id]
		if t.JobID != jobID {
			continue
		}
		if state != "" && t.State != state {
			continue
		}
		all = append(all, *t)
	}
	total := len(all)
	if offset > len(all) {
		return nil, total, nil
	}
	all = all[offset:]
	if limit > 0 && limit < len(all) {
		all = all[:limit]
	}
	return all, total, nil
}

func (m *Memory) GetTask(_ context.Context, id string) (*model.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *t
	return &cp, nil
}

func (m *Memory) GetTaskResults(_ context.Context, jobID string, includeFailed bool) ([]model.Task, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	complete := true
	var out []model.Task
	for _, id := range m.order {
		t := m.tasks[id]
		if t.JobID != jobID {
			continue
		}
		switch t.State {
		case model.TaskPending, model.TaskAssigned, model.TaskRunning:
			complete = false
		case model.TaskSucceeded:
			out = append(out, *t)
		case model.TaskFailed:
			if includeFailed {
				out = append(out, *t)
			}
		}
	}
	return out, complete, nil
}

func (m *Memory) CancelJobTasks(_ context.Context, jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[jobID]
	if !ok {
		return ErrNotFound
	}
	j.State = model.JobCancelled
	j.UpdatedAt = time.Now().UTC()
	for _, t := range m.tasks {
		if t.JobID == jobID && (t.State == model.TaskPending || t.State == model.TaskAssigned) {
			t.State = model.TaskCancelled
			t.UpdatedAt = time.Now().UTC()
		}
	}
	return nil
}

func (m *Memory) DequeuePending(_ context.Context, workerID string, free model.Resources, leaseID string, leaseTTL time.Duration) (*model.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	type cand struct {
		id       string
		priority int32
		created  time.Time
	}
	var best *cand
	for _, id := range m.order {
		t := m.tasks[id]
		if t.State != model.TaskPending {
			continue
		}
		j := m.jobs[t.JobID]
		if j == nil || (j.State != model.JobPending && j.State != model.JobRunning) {
			continue
		}
		if j.Resources.CPU > free.CPU || j.Resources.MemoryBytes > free.MemoryBytes || j.Resources.GPU > free.GPU {
			continue
		}
		c := cand{id: id, priority: j.Priority, created: t.CreatedAt}
		if best == nil || c.priority > best.priority || (c.priority == best.priority && c.created.Before(best.created)) {
			best = &c
		}
	}
	if best == nil {
		return nil, nil
	}

	t := m.tasks[best.id]
	deadline := time.Now().UTC().Add(leaseTTL)
	t.State = model.TaskAssigned
	t.WorkerID = workerID
	t.LeaseID = leaseID
	t.LeaseDeadline = &deadline
	t.Attempt++
	t.UpdatedAt = time.Now().UTC()

	j := m.jobs[t.JobID]
	if j.State == model.JobPending {
		j.State = model.JobRunning
		j.UpdatedAt = time.Now().UTC()
	}
	cp := *t
	return &cp, nil
}

func (m *Memory) MarkTaskRunning(_ context.Context, taskID, workerID, leaseID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok || t.WorkerID != workerID || t.LeaseID != leaseID || t.State != model.TaskAssigned {
		return false, nil
	}
	t.State = model.TaskRunning
	t.UpdatedAt = time.Now().UTC()
	return true, nil
}

func (m *Memory) CompleteTask(_ context.Context, taskID, workerID, leaseID string, result model.TaskResult) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok || t.WorkerID != workerID || t.LeaseID != leaseID {
		return false, nil
	}
	if t.State != model.TaskAssigned && t.State != model.TaskRunning {
		return false, nil
	}
	if result.Success {
		t.State = model.TaskSucceeded
	} else {
		t.State = model.TaskFailed
	}
	r := result
	t.Result = &r
	t.LeaseID = ""
	t.LeaseDeadline = nil
	t.UpdatedAt = time.Now().UTC()

	completed, failed := int32(0), int32(0)
	if result.Success {
		completed = 1
	} else {
		failed = 1
	}
	if err := m.bumpJobLocked(t.JobID, completed, failed); err != nil {
		return false, err
	}
	return true, nil
}

func (m *Memory) UpsertWorker(_ context.Context, w *model.Worker) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *w
	m.workers[w.ID] = &cp
	return nil
}

func (m *Memory) GetWorker(_ context.Context, id string) (*model.Worker, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.workers[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *w
	return &cp, nil
}

func (m *Memory) Heartbeat(_ context.Context, workerID string, free model.Resources, _ []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.workers[workerID]
	if !ok {
		return ErrNotFound
	}
	w.FreeCPU = free.CPU
	w.FreeMemoryBytes = free.MemoryBytes
	w.FreeGPU = free.GPU
	w.LastHeartbeat = time.Now().UTC()
	w.Status = "alive"
	return nil
}

func (m *Memory) ListAliveWorkers(_ context.Context) ([]model.Worker, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []model.Worker
	for _, w := range m.workers {
		if w.Status == "alive" {
			out = append(out, *w)
		}
	}
	return out, nil
}

func (m *Memory) ReclaimExpiredLeases(_ context.Context, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for _, t := range m.tasks {
		if (t.State == model.TaskAssigned || t.State == model.TaskRunning) &&
			t.LeaseDeadline != nil && t.LeaseDeadline.Before(now) {
			t.State = model.TaskPending
			t.WorkerID = ""
			t.LeaseID = ""
			t.LeaseDeadline = nil
			t.UpdatedAt = now
			n++
		}
	}
	return n, nil
}
