"""Run handle — poll until the job finishes and decode results."""

from __future__ import annotations

import pickle
import time
from typing import Any, Optional

from atlas.client import Client
from atlas._proto.atlas.v1 import common_pb2


def _decode_output(blob: bytes) -> Any:
    """Unwrap executor envelope {"ok", "value"} when present."""
    obj = pickle.loads(blob)
    if isinstance(obj, dict) and "ok" in obj and "value" in obj:
        return obj["value"]
    return obj


class Run:
    def __init__(self, client: Client, job: common_pb2.Job):
        self._client = client
        self.job_id = job.id
        self.name = job.name
        self._job = job

    def refresh(self) -> common_pb2.Job:
        self._job = self._client.get_job(self.job_id)
        return self._job

    @property
    def state(self) -> str:
        return common_pb2.JobState.Name(self.refresh().state)

    def cancel(self) -> None:
        self._job = self._client.cancel_job(self.job_id)

    def wait(
        self,
        *,
        poll_interval: float = 0.5,
        timeout: Optional[float] = None,
        raise_on_error: bool = True,
    ) -> list[Any]:
        """Block until all tasks finish. Returns decoded successful outputs in task order."""
        deadline = None if timeout is None else time.monotonic() + timeout
        while True:
            resp = self._client.get_task_results(self.job_id, include_failed=True)
            if resp.complete:
                results: list[Any] = []
                errors: list[str] = []
                for entry in resp.results:
                    if entry.state == common_pb2.TASK_STATE_SUCCEEDED and entry.result:
                        results.append(_decode_output(entry.result.output))
                    elif entry.state == common_pb2.TASK_STATE_FAILED:
                        err = entry.result.error if entry.result else "unknown failure"
                        errors.append(f"{entry.task_key or entry.task_id}: {err}")
                if errors and raise_on_error:
                    raise RuntimeError(
                        f"job {self.job_id} finished with failures: " + "; ".join(errors)
                    )
                return results

            if deadline is not None and time.monotonic() >= deadline:
                raise TimeoutError(f"job {self.job_id} still incomplete after {timeout}s")
            time.sleep(poll_interval)
