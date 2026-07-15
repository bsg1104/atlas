package api_test

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/atlas-compute/atlas/coordinator/internal/api"
	"github.com/atlas-compute/atlas/coordinator/internal/scheduler"
	"github.com/atlas-compute/atlas/coordinator/internal/store"
	atlasv1 "github.com/atlas-compute/atlas/gen/go/atlas/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func startTestServer(t *testing.T) (atlasv1.JobServiceClient, atlasv1.WorkerServiceClient, func()) {
	t.Helper()
	st := store.NewMemory()
	sched := scheduler.New(st, time.Second)
	srv := api.New(st, sched, slog.Default())

	lis := bufconn.Listen(1 << 20)
	gs := grpc.NewServer()
	atlasv1.RegisterJobServiceServer(gs, srv)
	atlasv1.RegisterWorkerServiceServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)

	cleanup := func() {
		_ = conn.Close()
		gs.Stop()
		_ = lis.Close()
	}
	return atlasv1.NewJobServiceClient(conn), atlasv1.NewWorkerServiceClient(conn), cleanup
}

func TestSubmitPollComplete(t *testing.T) {
	jobs, workers, cleanup := startTestServer(t)
	defer cleanup()
	ctx := context.Background()

	reg, err := workers.Register(ctx, &atlasv1.RegisterRequest{
		Capabilities: &atlasv1.WorkerCapabilities{
			Hostname: "test", Cpu: 4, MemoryBytes: 1 << 30,
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, reg.WorkerId)

	_, err = workers.Heartbeat(ctx, &atlasv1.HeartbeatRequest{
		WorkerId: reg.WorkerId, FreeCpu: 4, FreeMemoryBytes: 1 << 30,
	})
	require.NoError(t, err)

	sub, err := jobs.SubmitJob(ctx, &atlasv1.SubmitJobRequest{
		Name: "monte-carlo",
		Resources: &atlasv1.ResourceReq{Cpu: 1, MemoryBytes: 1 << 20},
		PayloadTemplate: &atlasv1.TaskPayload{Runtime: "python", Blob: []byte("callable")},
		Tasks: []*atlasv1.TaskSpec{
			{TaskKey: "seed-1", Params: []byte(`{"seed":1}`)},
			{TaskKey: "seed-2", Params: []byte(`{"seed":2}`)},
		},
	})
	require.NoError(t, err)
	jobID := sub.Job.Id

	for i := 0; i < 2; i++ {
		poll, err := workers.PollTask(ctx, &atlasv1.PollTaskRequest{WorkerId: reg.WorkerId, MaxTasks: 1})
		require.NoError(t, err)
		require.Len(t, poll.Tasks, 1)
		at := poll.Tasks[0]

		_, err = workers.ReportTaskStart(ctx, &atlasv1.ReportTaskStartRequest{
			WorkerId: reg.WorkerId, TaskId: at.TaskId, LeaseId: at.LeaseId,
		})
		require.NoError(t, err)

		_, err = workers.ReportTaskComplete(ctx, &atlasv1.ReportTaskCompleteRequest{
			WorkerId: reg.WorkerId, TaskId: at.TaskId, LeaseId: at.LeaseId,
			Result: &atlasv1.TaskResult{Success: true, Output: []byte("42"), RuntimeMs: 3},
		})
		require.NoError(t, err)
	}

	got, err := jobs.GetJob(ctx, &atlasv1.GetJobRequest{JobId: jobID})
	require.NoError(t, err)
	require.Equal(t, atlasv1.JobState_JOB_STATE_SUCCEEDED, got.Job.State)
	require.Equal(t, int32(2), got.Job.CompletedTasks)

	res, err := jobs.GetTaskResults(ctx, &atlasv1.GetTaskResultsRequest{JobId: jobID})
	require.NoError(t, err)
	require.True(t, res.Complete)
	require.Len(t, res.Results, 2)
}
