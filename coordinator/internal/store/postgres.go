package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	cfg.MaxConns = 32
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() { p.pool.Close() }

func (p *Postgres) CreateJob(ctx context.Context, job *model.Job, tasks []model.Task) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO jobs (
			id, name, state, cpu, memory_bytes, gpu, priority, runtime,
			payload_blob, entrypoint, total_tasks, completed_tasks, failed_tasks,
			created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,0,0,$12,$13)`,
		job.ID, job.Name, string(job.State), job.Resources.CPU, job.Resources.MemoryBytes,
		job.Resources.GPU, job.Priority, job.Runtime, job.PayloadBlob, job.Entrypoint,
		job.TotalTasks, job.CreatedAt, job.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert job: %w", err)
	}

	batch := &pgx.Batch{}
	for _, t := range tasks {
		batch.Queue(`
			INSERT INTO tasks (
				id, job_id, task_key, state, attempt, params, created_at, updated_at
			) VALUES ($1,$2,$3,$4,0,$5,$6,$7)`,
			t.ID, t.JobID, t.TaskKey, string(t.State), t.Params, t.CreatedAt, t.UpdatedAt,
		)
	}
	br := tx.SendBatch(ctx, batch)
	if err := br.Close(); err != nil {
		return fmt.Errorf("insert tasks: %w", err)
	}
	return tx.Commit(ctx)
}

func (p *Postgres) GetJob(ctx context.Context, id string) (*model.Job, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id, name, state, cpu, memory_bytes, gpu, priority, runtime,
		       payload_blob, entrypoint, total_tasks, completed_tasks, failed_tasks,
		       created_at, updated_at
		FROM jobs WHERE id = $1`, id)

	var j model.Job
	var state string
	err := row.Scan(
		&j.ID, &j.Name, &state, &j.Resources.CPU, &j.Resources.MemoryBytes, &j.Resources.GPU,
		&j.Priority, &j.Runtime, &j.PayloadBlob, &j.Entrypoint, &j.TotalTasks,
		&j.CompletedTasks, &j.FailedTasks, &j.CreatedAt, &j.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	j.State = model.JobState(state)
	return &j, nil
}

func (p *Postgres) UpdateJobState(ctx context.Context, id string, state model.JobState) error {
	tag, err := p.pool.Exec(ctx, `
		UPDATE jobs SET state = $2, updated_at = now() WHERE id = $1`, id, string(state))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) IncrementJobCounters(ctx context.Context, jobID string, completed, failed int32) error {
	_, err := p.pool.Exec(ctx, `
		UPDATE jobs SET
			completed_tasks = completed_tasks + $2,
			failed_tasks = failed_tasks + $3,
			state = CASE
				WHEN completed_tasks + failed_tasks + $2 + $3 >= total_tasks THEN
					CASE WHEN failed_tasks + $3 > 0 THEN 'failed' ELSE 'succeeded' END
				WHEN state = 'pending' THEN 'running'
				ELSE state
			END,
			updated_at = now()
		WHERE id = $1`, jobID, completed, failed)
	return err
}

func (p *Postgres) ListTasks(ctx context.Context, jobID string, state model.TaskState, limit, offset int) ([]model.Task, int, error) {
	if limit <= 0 {
		limit = 100
	}
	var total int
	var err error
	if state == "" {
		err = p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE job_id = $1`, jobID).Scan(&total)
	} else {
		err = p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE job_id = $1 AND state = $2`, jobID, string(state)).Scan(&total)
	}
	if err != nil {
		return nil, 0, err
	}

	var rows pgx.Rows
	if state == "" {
		rows, err = p.pool.Query(ctx, `
			SELECT id, job_id, task_key, state, attempt, COALESCE(worker_id,''), COALESCE(lease_id,''),
			       lease_deadline, params, result_success, result_output, result_error, runtime_ms,
			       created_at, updated_at
			FROM tasks WHERE job_id = $1 ORDER BY created_at LIMIT $2 OFFSET $3`, jobID, limit, offset)
	} else {
		rows, err = p.pool.Query(ctx, `
			SELECT id, job_id, task_key, state, attempt, COALESCE(worker_id,''), COALESCE(lease_id,''),
			       lease_deadline, params, result_success, result_output, result_error, runtime_ms,
			       created_at, updated_at
			FROM tasks WHERE job_id = $1 AND state = $2 ORDER BY created_at LIMIT $3 OFFSET $4`,
			jobID, string(state), limit, offset)
	}
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, t)
	}
	return out, total, rows.Err()
}

func (p *Postgres) GetTask(ctx context.Context, id string) (*model.Task, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT t.id, t.job_id, t.task_key, t.state, t.attempt, COALESCE(t.worker_id,''), COALESCE(t.lease_id,''),
		       t.lease_deadline, t.params, t.result_success, t.result_output, t.result_error, t.runtime_ms,
		       t.created_at, t.updated_at,
		       j.cpu, j.memory_bytes, j.gpu, j.priority, j.payload_blob, j.runtime, j.entrypoint
		FROM tasks t JOIN jobs j ON j.id = t.job_id WHERE t.id = $1`, id)
	t, err := scanTaskJoined(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (p *Postgres) GetTaskResults(ctx context.Context, jobID string, includeFailed bool) ([]model.Task, bool, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, job_id, task_key, state, attempt, COALESCE(worker_id,''), COALESCE(lease_id,''),
		       lease_deadline, params, result_success, result_output, result_error, runtime_ms,
		       created_at, updated_at
		FROM tasks WHERE job_id = $1 ORDER BY created_at`, jobID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	complete := true
	var out []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, false, err
		}
		switch t.State {
		case model.TaskPending, model.TaskAssigned, model.TaskRunning:
			complete = false
		case model.TaskSucceeded:
			out = append(out, t)
		case model.TaskFailed:
			if includeFailed {
				out = append(out, t)
			}
		}
	}
	return out, complete, rows.Err()
}

func (p *Postgres) CancelJobTasks(ctx context.Context, jobID string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		UPDATE tasks SET state = 'cancelled', updated_at = now()
		WHERE job_id = $1 AND state IN ('pending','assigned')`, jobID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE jobs SET state = 'cancelled', updated_at = now() WHERE id = $1`, jobID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DequeuePending uses FOR UPDATE SKIP LOCKED so multiple coordinator
// instances (or concurrent Poll RPCs) cannot hand the same task twice.
func (p *Postgres) DequeuePending(ctx context.Context, workerID string, free model.Resources, leaseID string, leaseTTL time.Duration) (*model.Task, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	deadline := time.Now().UTC().Add(leaseTTL)

	row := tx.QueryRow(ctx, `
		SELECT t.id
		FROM tasks t
		JOIN jobs j ON j.id = t.job_id
		WHERE t.state = 'pending'
		  AND j.state IN ('pending', 'running')
		  AND j.cpu <= $1
		  AND j.memory_bytes <= $2
		  AND j.gpu <= $3
		ORDER BY j.priority DESC, t.created_at ASC
		FOR UPDATE OF t SKIP LOCKED
		LIMIT 1`, free.CPU, free.MemoryBytes, free.GPU)

	var taskID string
	if err := row.Scan(&taskID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	_, err = tx.Exec(ctx, `
		UPDATE tasks SET
			state = 'assigned',
			worker_id = $2,
			lease_id = $3,
			lease_deadline = $4,
			attempt = attempt + 1,
			updated_at = now()
		WHERE id = $1`, taskID, workerID, leaseID, deadline)
	if err != nil {
		return nil, err
	}

	// Flip job to running on first assignment.
	_, err = tx.Exec(ctx, `
		UPDATE jobs SET state = 'running', updated_at = now()
		WHERE id = (SELECT job_id FROM tasks WHERE id = $1) AND state = 'pending'`, taskID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return p.GetTask(ctx, taskID)
}

func (p *Postgres) MarkTaskRunning(ctx context.Context, taskID, workerID, leaseID string) (bool, error) {
	tag, err := p.pool.Exec(ctx, `
		UPDATE tasks SET state = 'running', updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND lease_id = $3 AND state = 'assigned'`,
		taskID, workerID, leaseID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (p *Postgres) CompleteTask(ctx context.Context, taskID, workerID, leaseID string, result model.TaskResult) (bool, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	state := model.TaskSucceeded
	if !result.Success {
		state = model.TaskFailed
	}

	tag, err := tx.Exec(ctx, `
		UPDATE tasks SET
			state = $4,
			result_success = $5,
			result_output = $6,
			result_error = $7,
			runtime_ms = $8,
			lease_id = NULL,
			lease_deadline = NULL,
			updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND lease_id = $3
		  AND state IN ('assigned', 'running')`,
		taskID, workerID, leaseID, string(state),
		result.Success, result.Output, result.Error, result.RuntimeMs,
	)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, nil
	}

	var jobID string
	if err := tx.QueryRow(ctx, `SELECT job_id FROM tasks WHERE id = $1`, taskID).Scan(&jobID); err != nil {
		return false, err
	}

	completed, failed := int32(0), int32(0)
	if result.Success {
		completed = 1
	} else {
		failed = 1
	}
	_, err = tx.Exec(ctx, `
		UPDATE jobs SET
			completed_tasks = completed_tasks + $2,
			failed_tasks = failed_tasks + $3,
			state = CASE
				WHEN completed_tasks + failed_tasks + $2 + $3 >= total_tasks THEN
					CASE WHEN failed_tasks + $3 > 0 THEN 'failed' ELSE 'succeeded' END
				ELSE 'running'
			END,
			updated_at = now()
		WHERE id = $1`, jobID, completed, failed)
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (p *Postgres) UpsertWorker(ctx context.Context, w *model.Worker) error {
	_, err := p.pool.Exec(ctx, `
		INSERT INTO workers (
			id, hostname, cpu, memory_bytes, gpu, architecture, labels,
			free_cpu, free_memory_bytes, free_gpu, last_heartbeat, registered_at, status
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'alive')
		ON CONFLICT (id) DO UPDATE SET
			hostname = EXCLUDED.hostname,
			cpu = EXCLUDED.cpu,
			memory_bytes = EXCLUDED.memory_bytes,
			gpu = EXCLUDED.gpu,
			architecture = EXCLUDED.architecture,
			labels = EXCLUDED.labels,
			free_cpu = EXCLUDED.free_cpu,
			free_memory_bytes = EXCLUDED.free_memory_bytes,
			free_gpu = EXCLUDED.free_gpu,
			last_heartbeat = EXCLUDED.last_heartbeat,
			status = 'alive'`,
		w.ID, w.Hostname, w.CPU, w.MemoryBytes, w.GPU, w.Architecture, w.Labels,
		w.FreeCPU, w.FreeMemoryBytes, w.FreeGPU, w.LastHeartbeat, w.RegisteredAt,
	)
	return err
}

func (p *Postgres) GetWorker(ctx context.Context, id string) (*model.Worker, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id, hostname, cpu, memory_bytes, gpu, architecture, labels,
		       free_cpu, free_memory_bytes, free_gpu, last_heartbeat, registered_at, status
		FROM workers WHERE id = $1`, id)
	var w model.Worker
	err := row.Scan(
		&w.ID, &w.Hostname, &w.CPU, &w.MemoryBytes, &w.GPU, &w.Architecture, &w.Labels,
		&w.FreeCPU, &w.FreeMemoryBytes, &w.FreeGPU, &w.LastHeartbeat, &w.RegisteredAt, &w.Status,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (p *Postgres) Heartbeat(ctx context.Context, workerID string, free model.Resources, running []string) error {
	_, err := p.pool.Exec(ctx, `
		UPDATE workers SET
			free_cpu = $2,
			free_memory_bytes = $3,
			free_gpu = $4,
			last_heartbeat = now(),
			status = 'alive'
		WHERE id = $1`, workerID, free.CPU, free.MemoryBytes, free.GPU)
	return err
}

func (p *Postgres) ListAliveWorkers(ctx context.Context) ([]model.Worker, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, hostname, cpu, memory_bytes, gpu, architecture, labels,
		       free_cpu, free_memory_bytes, free_gpu, last_heartbeat, registered_at, status
		FROM workers WHERE status = 'alive'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Worker
	for rows.Next() {
		var w model.Worker
		if err := rows.Scan(
			&w.ID, &w.Hostname, &w.CPU, &w.MemoryBytes, &w.GPU, &w.Architecture, &w.Labels,
			&w.FreeCPU, &w.FreeMemoryBytes, &w.FreeGPU, &w.LastHeartbeat, &w.RegisteredAt, &w.Status,
		); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (p *Postgres) ReclaimExpiredLeases(ctx context.Context, now time.Time) (int64, error) {
	tag, err := p.pool.Exec(ctx, `
		UPDATE tasks SET
			state = 'pending',
			worker_id = NULL,
			lease_id = NULL,
			lease_deadline = NULL,
			updated_at = now()
		WHERE state IN ('assigned', 'running')
		  AND lease_deadline IS NOT NULL
		  AND lease_deadline < $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanTask(row scannable) (model.Task, error) {
	var t model.Task
	var state string
	var deadline *time.Time
	var success *bool
	var output []byte
	var errMsg *string
	var runtimeMs *int64
	err := row.Scan(
		&t.ID, &t.JobID, &t.TaskKey, &state, &t.Attempt, &t.WorkerID, &t.LeaseID,
		&deadline, &t.Params, &success, &output, &errMsg, &runtimeMs,
		&t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return t, err
	}
	t.State = model.TaskState(state)
	t.LeaseDeadline = deadline
	if success != nil {
		r := model.TaskResult{Success: *success, Output: output}
		if errMsg != nil {
			r.Error = *errMsg
		}
		if runtimeMs != nil {
			r.RuntimeMs = *runtimeMs
		}
		t.Result = &r
	}
	return t, nil
}

func scanTaskJoined(row scannable) (model.Task, error) {
	var t model.Task
	var state string
	var deadline *time.Time
	var success *bool
	var output []byte
	var errMsg *string
	var runtimeMs *int64
	err := row.Scan(
		&t.ID, &t.JobID, &t.TaskKey, &state, &t.Attempt, &t.WorkerID, &t.LeaseID,
		&deadline, &t.Params, &success, &output, &errMsg, &runtimeMs,
		&t.CreatedAt, &t.UpdatedAt,
		&t.Resources.CPU, &t.Resources.MemoryBytes, &t.Resources.GPU,
		&t.Priority, &t.Payload, &t.Runtime, &t.Entrypoint,
	)
	if err != nil {
		return t, err
	}
	t.State = model.TaskState(state)
	t.LeaseDeadline = deadline
	if success != nil {
		r := model.TaskResult{Success: *success, Output: output}
		if errMsg != nil {
			r.Error = *errMsg
		}
		if runtimeMs != nil {
			r.RuntimeMs = *runtimeMs
		}
		t.Result = &r
	}
	return t, nil
}
