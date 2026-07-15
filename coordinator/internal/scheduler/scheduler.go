// Package scheduler decides which pending task a worker should run.
//
// Phase 1 policy: priority → FIFO among tasks that fit free capacity.
// The store performs the atomic dequeue (SKIP LOCKED / in-memory lock);
// this package owns policy knobs and future multi-dimensional scoring.
package scheduler

import (
	"context"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/model"
	"github.com/atlas-compute/atlas/coordinator/internal/store"
	"github.com/google/uuid"
)

const DefaultLeaseTTL = 30 * time.Second

type Scheduler struct {
	store    store.Store
	leaseTTL time.Duration
}

func New(s store.Store, leaseTTL time.Duration) *Scheduler {
	if leaseTTL <= 0 {
		leaseTTL = DefaultLeaseTTL
	}
	return &Scheduler{store: s, leaseTTL: leaseTTL}
}

// Assign pulls up to max tasks that fit the worker's free resources.
func (s *Scheduler) Assign(ctx context.Context, workerID string, free model.Resources, max int) ([]model.Task, error) {
	if max <= 0 {
		max = 1
	}
	var out []model.Task
	remaining := free
	for i := 0; i < max; i++ {
		leaseID := uuid.NewString()
		t, err := s.store.DequeuePending(ctx, workerID, remaining, leaseID, s.leaseTTL)
		if err != nil {
			return out, err
		}
		if t == nil {
			break
		}
		out = append(out, *t)
		remaining.CPU -= t.Resources.CPU
		remaining.MemoryBytes -= t.Resources.MemoryBytes
		remaining.GPU -= t.Resources.GPU
		if remaining.CPU <= 0 && remaining.GPU <= 0 {
			break
		}
	}
	return out, nil
}

func (s *Scheduler) LeaseTTL() time.Duration { return s.leaseTTL }
