package api

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/convert"
	"github.com/atlas-compute/atlas/coordinator/internal/model"
	"github.com/atlas-compute/atlas/coordinator/internal/scheduler"
	"github.com/atlas-compute/atlas/coordinator/internal/store"
	atlasv1 "github.com/atlas-compute/atlas/gen/go/atlas/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	atlasv1.UnimplementedJobServiceServer
	atlasv1.UnimplementedWorkerServiceServer

	store     store.Store
	scheduler *scheduler.Scheduler
	log       *slog.Logger

	heartbeatInterval time.Duration
}

func New(st store.Store, sched *scheduler.Scheduler, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{
		store:             st,
		scheduler:         sched,
		log:               log,
		heartbeatInterval: 5 * time.Second,
	}
}

func (s *Server) SubmitJob(ctx context.Context, req *atlasv1.SubmitJobRequest) (*atlasv1.SubmitJobResponse, error) {
	if req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "name required")
	}
	if len(req.GetTasks()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "at least one task required")
	}
	if req.GetPayloadTemplate() == nil || len(req.GetPayloadTemplate().GetBlob()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "payload_template.blob required")
	}

	now := time.Now().UTC()
	res := convert.ResourcesFromProto(req.GetResources())
	runtime := req.GetPayloadTemplate().GetRuntime()
	if runtime == "" {
		runtime = "python"
	}

	job := &model.Job{
		ID:          uuid.NewString(),
		Name:        req.Name,
		State:       model.JobPending,
		Resources:   res,
		Priority:    req.Priority,
		Runtime:     runtime,
		PayloadBlob: req.PayloadTemplate.Blob,
		Entrypoint:  req.PayloadTemplate.Entrypoint,
		TotalTasks:  int32(len(req.Tasks)),
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	tasks := make([]model.Task, 0, len(req.Tasks))
	for _, spec := range req.Tasks {
		tasks = append(tasks, model.Task{
			ID:        uuid.NewString(),
			JobID:     job.ID,
			TaskKey:   spec.TaskKey,
			State:     model.TaskPending,
			Params:    spec.Params,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}

	if err := s.store.CreateJob(ctx, job, tasks); err != nil {
		s.log.Error("create job", "err", err)
		return nil, status.Errorf(codes.Internal, "create job: %v", err)
	}
	s.log.Info("job submitted", "job_id", job.ID, "tasks", job.TotalTasks, "name", job.Name)
	return &atlasv1.SubmitJobResponse{Job: convert.JobToProto(job)}, nil
}

func (s *Server) GetJob(ctx context.Context, req *atlasv1.GetJobRequest) (*atlasv1.GetJobResponse, error) {
	j, err := s.store.GetJob(ctx, req.GetJobId())
	if err != nil {
		return nil, mapErr(err)
	}
	return &atlasv1.GetJobResponse{Job: convert.JobToProto(j)}, nil
}

func (s *Server) ListTasks(ctx context.Context, req *atlasv1.ListTasksRequest) (*atlasv1.ListTasksResponse, error) {
	state := convert.TaskStateFromProto(req.GetStateFilter())
	tasks, total, err := s.store.ListTasks(ctx, req.GetJobId(), state, int(req.GetLimit()), int(req.GetOffset()))
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]*atlasv1.Task, 0, len(tasks))
	for i := range tasks {
		out = append(out, convert.TaskToProto(&tasks[i]))
	}
	return &atlasv1.ListTasksResponse{Tasks: out, Total: int32(total)}, nil
}

func (s *Server) CancelJob(ctx context.Context, req *atlasv1.CancelJobRequest) (*atlasv1.CancelJobResponse, error) {
	if err := s.store.CancelJobTasks(ctx, req.GetJobId()); err != nil {
		return nil, mapErr(err)
	}
	j, err := s.store.GetJob(ctx, req.GetJobId())
	if err != nil {
		return nil, mapErr(err)
	}
	return &atlasv1.CancelJobResponse{Job: convert.JobToProto(j)}, nil
}

func (s *Server) GetTaskResults(ctx context.Context, req *atlasv1.GetTaskResultsRequest) (*atlasv1.GetTaskResultsResponse, error) {
	tasks, complete, err := s.store.GetTaskResults(ctx, req.GetJobId(), req.GetIncludeFailed())
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]*atlasv1.TaskResultEntry, 0, len(tasks))
	for i := range tasks {
		t := &tasks[i]
		entry := &atlasv1.TaskResultEntry{
			TaskId:  t.ID,
			TaskKey: t.TaskKey,
			State:   convert.TaskStateToProto(t.State),
		}
		if t.Result != nil {
			entry.Result = &atlasv1.TaskResult{
				Success:   t.Result.Success,
				Output:    t.Result.Output,
				Error:     t.Result.Error,
				RuntimeMs: t.Result.RuntimeMs,
			}
		}
		out = append(out, entry)
	}
	return &atlasv1.GetTaskResultsResponse{Results: out, Complete: complete}, nil
}

func (s *Server) Register(ctx context.Context, req *atlasv1.RegisterRequest) (*atlasv1.RegisterResponse, error) {
	caps := req.GetCapabilities()
	if caps == nil {
		return nil, status.Error(codes.InvalidArgument, "capabilities required")
	}
	id := caps.GetWorkerId()
	if id == "" {
		id = uuid.NewString()
	}
	now := time.Now().UTC()
	w := &model.Worker{
		ID:              id,
		Hostname:        caps.Hostname,
		CPU:             caps.Cpu,
		MemoryBytes:     caps.MemoryBytes,
		GPU:             caps.Gpu,
		Architecture:    caps.Architecture,
		Labels:          caps.Labels,
		FreeCPU:         caps.Cpu,
		FreeMemoryBytes: caps.MemoryBytes,
		FreeGPU:         caps.Gpu,
		LastHeartbeat:   now,
		RegisteredAt:    now,
		Status:          "alive",
	}
	if err := s.store.UpsertWorker(ctx, w); err != nil {
		return nil, status.Errorf(codes.Internal, "register: %v", err)
	}
	s.log.Info("worker registered", "worker_id", id, "cpu", w.CPU, "mem", w.MemoryBytes)
	return &atlasv1.RegisterResponse{
		WorkerId:             id,
		HeartbeatIntervalMs:  s.heartbeatInterval.Milliseconds(),
		LeaseTtlMs:           s.scheduler.LeaseTTL().Milliseconds(),
	}, nil
}

func (s *Server) Heartbeat(ctx context.Context, req *atlasv1.HeartbeatRequest) (*atlasv1.HeartbeatResponse, error) {
	free := model.Resources{
		CPU:         req.GetFreeCpu(),
		MemoryBytes: req.GetFreeMemoryBytes(),
		GPU:         req.GetFreeGpu(),
	}
	if err := s.store.Heartbeat(ctx, req.GetWorkerId(), free, req.GetRunningTaskIds()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "unknown worker; re-register")
		}
		return nil, status.Errorf(codes.Internal, "heartbeat: %v", err)
	}
	return &atlasv1.HeartbeatResponse{Ok: true}, nil
}

func (s *Server) PollTask(ctx context.Context, req *atlasv1.PollTaskRequest) (*atlasv1.PollTaskResponse, error) {
	w, err := s.store.GetWorker(ctx, req.GetWorkerId())
	if err != nil {
		return nil, mapErr(err)
	}
	free := model.Resources{
		CPU:         w.FreeCPU,
		MemoryBytes: w.FreeMemoryBytes,
		GPU:         w.FreeGPU,
	}
	// Prefer heartbeat-reported free capacity; fall back to full machine if never heartbeated.
	if free.CPU == 0 && free.MemoryBytes == 0 {
		free = model.Resources{CPU: w.CPU, MemoryBytes: w.MemoryBytes, GPU: w.GPU}
	}

	tasks, err := s.scheduler.Assign(ctx, req.GetWorkerId(), free, int(req.GetMaxTasks()))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "assign: %v", err)
	}
	out := make([]*atlasv1.AssignedTask, 0, len(tasks))
	for i := range tasks {
		out = append(out, convert.AssignedTaskToProto(&tasks[i]))
		s.log.Info("task assigned", "task_id", tasks[i].ID, "worker_id", req.WorkerId, "job_id", tasks[i].JobID)
	}
	return &atlasv1.PollTaskResponse{Tasks: out}, nil
}

func (s *Server) ReportTaskStart(ctx context.Context, req *atlasv1.ReportTaskStartRequest) (*atlasv1.ReportTaskStartResponse, error) {
	ok, err := s.store.MarkTaskRunning(ctx, req.GetTaskId(), req.GetWorkerId(), req.GetLeaseId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "start: %v", err)
	}
	return &atlasv1.ReportTaskStartResponse{Accepted: ok}, nil
}

func (s *Server) ReportTaskComplete(ctx context.Context, req *atlasv1.ReportTaskCompleteRequest) (*atlasv1.ReportTaskCompleteResponse, error) {
	r := req.GetResult()
	if r == nil {
		return nil, status.Error(codes.InvalidArgument, "result required")
	}
	ok, err := s.store.CompleteTask(ctx, req.GetTaskId(), req.GetWorkerId(), req.GetLeaseId(), model.TaskResult{
		Success:   r.Success,
		Output:    r.Output,
		Error:     r.Error,
		RuntimeMs: r.RuntimeMs,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "complete: %v", err)
	}
	s.log.Info("task complete", "task_id", req.TaskId, "success", r.Success, "accepted", ok)
	return &atlasv1.ReportTaskCompleteResponse{Accepted: ok}, nil
}

func mapErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return status.Error(codes.NotFound, "not found")
	}
	return status.Errorf(codes.Internal, "%v", err)
}
