// Package model holds coordinator domain types.
// Kept separate from protobuf so the scheduler/store never grow wire-format
// concerns; conversion lives at the API boundary.
package model

import "time"

type JobState string

const (
	JobPending   JobState = "pending"
	JobRunning   JobState = "running"
	JobSucceeded JobState = "succeeded"
	JobFailed    JobState = "failed"
	JobCancelled JobState = "cancelled"
)

type TaskState string

const (
	TaskPending   TaskState = "pending"
	TaskAssigned  TaskState = "assigned"
	TaskRunning   TaskState = "running"
	TaskSucceeded TaskState = "succeeded"
	TaskFailed    TaskState = "failed"
	TaskCancelled TaskState = "cancelled"
)

type Resources struct {
	CPU         int32
	MemoryBytes int64
	GPU         int32
}

type Job struct {
	ID             string
	Name           string
	State          JobState
	Resources      Resources
	Priority       int32
	Runtime        string
	PayloadBlob    []byte
	Entrypoint     string
	TotalTasks     int32
	CompletedTasks int32
	FailedTasks    int32
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type TaskResult struct {
	Success   bool
	Output    []byte
	Error     string
	RuntimeMs int64
}

type Task struct {
	ID            string
	JobID         string
	TaskKey       string
	State         TaskState
	Attempt       int32
	WorkerID      string
	LeaseID       string
	LeaseDeadline *time.Time
	Params        []byte
	Result        *TaskResult
	CreatedAt     time.Time
	UpdatedAt     time.Time
	// Denormalized from the parent job for scheduling decisions without a join
	// on every dequeue (populated by store queries, not always persisted twice).
	Resources Resources
	Priority  int32
	Payload   []byte
	Runtime   string
	Entrypoint string
}

type Worker struct {
	ID               string
	Hostname         string
	CPU              int32
	MemoryBytes      int64
	GPU              int32
	Architecture     string
	Labels           []string
	FreeCPU          int32
	FreeMemoryBytes  int64
	FreeGPU          int32
	LastHeartbeat    time.Time
	RegisteredAt     time.Time
	Status           string // alive | dead | draining
}
