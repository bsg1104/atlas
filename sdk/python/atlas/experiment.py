"""@experiment decorator — the primary researcher-facing API."""

from __future__ import annotations

from dataclasses import dataclass
from itertools import product
from typing import Any, Callable, Optional

import cloudpickle
import pickle

from atlas.client import Client
from atlas.run import Run


def _parse_memory(mem: str | int) -> int:
    if isinstance(mem, int):
        return mem
    s = mem.strip().upper()
    units = {"B": 1, "KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30, "TB": 1 << 40}
    for suffix, mul in sorted(units.items(), key=lambda x: -len(x[0])):
        if s.endswith(suffix):
            return int(float(s[: -len(suffix)]) * mul)
    return int(s)


def _is_fanout(v: Any) -> bool:
    if isinstance(v, (str, bytes, dict)):
        return False
    return isinstance(v, (list, tuple, range)) or (
        hasattr(v, "__iter__") and not isinstance(v, (str, bytes, dict))
    )


def _fanout_arg_name(key: str) -> str:
    # seeds -> seed so submit(seeds=range(N)) matches def f(seed, ...)
    if key.endswith("s") and len(key) > 1:
        return key[:-1]
    return key


def expand_param_grid(grid: dict[str, Any]) -> list[dict[str, Any]]:
    """Expand kwargs into per-task kwarg dicts (cartesian product of iterables)."""
    if not grid:
        return [{}]

    axes: list[tuple[str, list[Any]]] = []
    scalars: dict[str, Any] = {}
    for k, v in grid.items():
        if _is_fanout(v):
            axes.append((_fanout_arg_name(k), list(v)))
        else:
            scalars[k] = v

    if not axes:
        return [dict(scalars)]

    names = [a[0] for a in axes]
    out: list[dict[str, Any]] = []
    for combo in product(*(a[1] for a in axes)):
        params = dict(scalars)
        for name, val in zip(names, combo):
            params[name] = val
        params["_task_key"] = f"{names[0]}={combo[0]}"
        out.append(params)
    return out


@dataclass(frozen=True)
class ExperimentSpec:
    cpu: int = 1
    memory: str | int = "1GB"
    gpu: int = 0
    name: Optional[str] = None
    priority: int = 0


class Experiment:
    """Callable that also exposes .submit(...) for cluster execution."""

    def __init__(self, fn: Callable[..., Any], spec: ExperimentSpec):
        self._fn = fn
        self.spec = spec
        self.__name__ = getattr(fn, "__name__", "experiment")
        self.__doc__ = fn.__doc__
        self.__wrapped__ = fn

    def __call__(self, *args: Any, **kwargs: Any) -> Any:
        return self._fn(*args, **kwargs)

    def submit(self, client: Optional[Client] = None, **param_grid: Any) -> Run:
        """
        Submit one task per element of the cartesian product of iterable kwargs.

        Example:
            @experiment(cpu=2, memory="4GB")
            def simulate(seed, config):
                ...

            run = simulate.submit(seeds=range(100), config=cfg)
        """
        c = client or Client()
        fanout = expand_param_grid(param_grid)
        payload = cloudpickle.dumps(self._fn)
        task_params: list[tuple[str, bytes]] = []
        for i, p in enumerate(fanout):
            key = str(p.pop("_task_key", i))
            task_params.append(
                (key, pickle.dumps(p, protocol=pickle.HIGHEST_PROTOCOL))
            )

        job = c.submit_job(
            name=self.spec.name or self.__name__,
            payload_blob=payload,
            task_params=task_params,
            cpu=self.spec.cpu,
            memory_bytes=_parse_memory(self.spec.memory),
            gpu=self.spec.gpu,
            priority=self.spec.priority,
        )
        return Run(c, job)


def experiment(
    fn: Optional[Callable[..., Any]] = None,
    *,
    cpu: int = 1,
    memory: str | int = "1GB",
    gpu: int = 0,
    name: Optional[str] = None,
    priority: int = 0,
) -> Any:
    """Decorator: mark a function as an Atlas experiment."""

    spec = ExperimentSpec(cpu=cpu, memory=memory, gpu=gpu, name=name, priority=priority)

    def wrap(f: Callable[..., Any]) -> Experiment:
        return Experiment(f, spec)

    if fn is not None:
        return wrap(fn)
    return wrap
