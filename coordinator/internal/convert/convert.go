package convert

import (
	"time"

	atlasv1 "github.com/atlas-compute/atlas/gen/go/atlas/v1"
	"github.com/atlas-compute/atlas/coordinator/internal/model"
)

func ResourcesFromProto(r *atlasv1.ResourceReq) model.Resources {
	if r == nil {
		return model.Resources{CPU: 1, MemoryBytes: 1 << 30}
	}
	out := model.Resources{
		CPU:         r.Cpu,
		MemoryBytes: r.MemoryBytes,
		GPU:         r.Gpu,
	}
	if out.CPU <= 0 {
		out.CPU = 1
	}
	if out.MemoryBytes <= 0 {
		out.MemoryBytes = 1 << 30
	}
	return out
}

func ResourcesToProto(r model.Resources) *atlasv1.ResourceReq {
	return &atlasv1.ResourceReq{
		Cpu:         r.CPU,
		MemoryBytes: r.MemoryBytes,
		Gpu:         r.GPU,
	}
}

func JobToProto(j *model.Job) *atlasv1.Job {
	return &atlasv1.Job{
		Id:               j.ID,
		Name:             j.Name,
		State:            JobStateToProto(j.State),
		Resources:        ResourcesToProto(j.Resources),
		TotalTasks:       j.TotalTasks,
		CompletedTasks:   j.CompletedTasks,
		FailedTasks:      j.FailedTasks,
		CreatedAtUnixMs:  j.CreatedAt.UnixMilli(),
		UpdatedAtUnixMs:  j.UpdatedAt.UnixMilli(),
	}
}

func JobStateToProto(s model.JobState) atlasv1.JobState {
	switch s {
	case model.JobPending:
		return atlasv1.JobState_JOB_STATE_PENDING
	case model.JobRunning:
		return atlasv1.JobState_JOB_STATE_RUNNING
	case model.JobSucceeded:
		return atlasv1.JobState_JOB_STATE_SUCCEEDED
	case model.JobFailed:
		return atlasv1.JobState_JOB_STATE_FAILED
	case model.JobCancelled:
		return atlasv1.JobState_JOB_STATE_CANCELLED
	default:
		return atlasv1.JobState_JOB_STATE_UNSPECIFIED
	}
}

func TaskStateFromProto(s atlasv1.TaskState) model.TaskState {
	switch s {
	case atlasv1.TaskState_TASK_STATE_PENDING:
		return model.TaskPending
	case atlasv1.TaskState_TASK_STATE_ASSIGNED:
		return model.TaskAssigned
	case atlasv1.TaskState_TASK_STATE_RUNNING:
		return model.TaskRunning
	case atlasv1.TaskState_TASK_STATE_SUCCEEDED:
		return model.TaskSucceeded
	case atlasv1.TaskState_TASK_STATE_FAILED:
		return model.TaskFailed
	case atlasv1.TaskState_TASK_STATE_CANCELLED:
		return model.TaskCancelled
	default:
		return ""
	}
}

func TaskStateToProto(s model.TaskState) atlasv1.TaskState {
	switch s {
	case model.TaskPending:
		return atlasv1.TaskState_TASK_STATE_PENDING
	case model.TaskAssigned:
		return atlasv1.TaskState_TASK_STATE_ASSIGNED
	case model.TaskRunning:
		return atlasv1.TaskState_TASK_STATE_RUNNING
	case model.TaskSucceeded:
		return atlasv1.TaskState_TASK_STATE_SUCCEEDED
	case model.TaskFailed:
		return atlasv1.TaskState_TASK_STATE_FAILED
	case model.TaskCancelled:
		return atlasv1.TaskState_TASK_STATE_CANCELLED
	default:
		return atlasv1.TaskState_TASK_STATE_UNSPECIFIED
	}
}

func TaskToProto(t *model.Task) *atlasv1.Task {
	out := &atlasv1.Task{
		Id:              t.ID,
		JobId:           t.JobID,
		State:           TaskStateToProto(t.State),
		Resources:       ResourcesToProto(t.Resources),
		WorkerId:        t.WorkerID,
		Attempt:         t.Attempt,
		CreatedAtUnixMs: t.CreatedAt.UnixMilli(),
		UpdatedAtUnixMs: t.UpdatedAt.UnixMilli(),
	}
	if t.Result != nil {
		out.Result = &atlasv1.TaskResult{
			Success:   t.Result.Success,
			Output:    t.Result.Output,
			Error:     t.Result.Error,
			RuntimeMs: t.Result.RuntimeMs,
		}
	}
	return out
}

func AssignedTaskToProto(t *model.Task) *atlasv1.AssignedTask {
	var deadline int64
	if t.LeaseDeadline != nil {
		deadline = t.LeaseDeadline.UnixMilli()
	}
	return &atlasv1.AssignedTask{
		TaskId:              t.ID,
		JobId:               t.JobID,
		Resources:           ResourcesToProto(t.Resources),
		Payload: &atlasv1.TaskPayload{
			Runtime:    t.Runtime,
			Blob:       t.Payload,
			Entrypoint: t.Entrypoint,
		},
		Params:               t.Params,
		LeaseId:              t.LeaseID,
		LeaseDeadlineUnixMs:  deadline,
		Attempt:              t.Attempt,
	}
}

func Ms(t time.Time) int64 { return t.UnixMilli() }
