"""gRPC client for the Atlas coordinator JobService."""

from __future__ import annotations

import os
from typing import Optional

import grpc

from atlas._proto.atlas.v1 import coordinator_pb2, coordinator_pb2_grpc, common_pb2


class Client:
    def __init__(self, address: Optional[str] = None, *, timeout: float = 30.0):
        self.address = address or os.environ.get("ATLAS_COORDINATOR", "localhost:50051")
        self.timeout = timeout
        self._channel = grpc.insecure_channel(self.address)
        self._jobs = coordinator_pb2_grpc.JobServiceStub(self._channel)

    def close(self) -> None:
        self._channel.close()

    def __enter__(self) -> "Client":
        return self

    def __exit__(self, *args) -> None:
        self.close()

    def submit_job(
        self,
        *,
        name: str,
        payload_blob: bytes,
        task_params: list[tuple[str, bytes]],
        cpu: int = 1,
        memory_bytes: int = 1 << 30,
        gpu: int = 0,
        priority: int = 0,
        runtime: str = "python",
    ) -> common_pb2.Job:
        req = coordinator_pb2.SubmitJobRequest(
            name=name,
            resources=common_pb2.ResourceReq(
                cpu=cpu, memory_bytes=memory_bytes, gpu=gpu
            ),
            payload_template=common_pb2.TaskPayload(runtime=runtime, blob=payload_blob),
            tasks=[
                coordinator_pb2.TaskSpec(task_key=key, params=params)
                for key, params in task_params
            ],
            priority=priority,
        )
        return self._jobs.SubmitJob(req, timeout=self.timeout).job

    def get_job(self, job_id: str) -> common_pb2.Job:
        return self._jobs.GetJob(
            coordinator_pb2.GetJobRequest(job_id=job_id), timeout=self.timeout
        ).job

    def get_task_results(self, job_id: str, *, include_failed: bool = True):
        return self._jobs.GetTaskResults(
            coordinator_pb2.GetTaskResultsRequest(
                job_id=job_id, include_failed=include_failed
            ),
            timeout=self.timeout,
        )

    def cancel_job(self, job_id: str) -> common_pb2.Job:
        return self._jobs.CancelJob(
            coordinator_pb2.CancelJobRequest(job_id=job_id), timeout=self.timeout
        ).job
