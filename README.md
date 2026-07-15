# Atlas

Distributed compute platform for computational research.

Researchers submit experiments. Atlas schedules them across a cluster of CPU/GPU
workers, isolates execution, tracks results, and (in later phases) handles
retries, checkpoints, datasets, and aggregation.

This is **Phase 1**: a correct end-to-end loop —

```text
Python SDK  →  Coordinator (Go/gRPC)  →  Workers (C++20)  →  results
```

Not a mock. Not a CRUD app. The foundation of a production cluster scheduler.

## Quick start (local)

### Prerequisites

- Go 1.22+
- CMake 3.20+, C++20 compiler
- Python 3.10+
- `protoc`, `protoc-gen-go`, `protoc-gen-go-grpc`
- gRPC C++ (e.g. Anaconda or system packages)
- Docker (optional, for Compose)

### Generate stubs & build

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
# If using Anaconda for gRPC/protobuf:
export ATLAS_CMAKE_PREFIX=/opt/anaconda3
export CMAKE_PREFIX_PATH=/opt/anaconda3

make proto
make coordinator

cmake -S worker -B worker/build -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_PREFIX_PATH="${ATLAS_CMAKE_PREFIX:-/opt/anaconda3}"
cmake --build worker/build -j

pip install -e "./sdk/python[dev]"
```

### Run without Docker

Terminal 1 — coordinator (in-memory store if `ATLAS_DB_DSN` unset):

```bash
./coordinator/bin/coordinator
# or: cd coordinator && go run ./cmd/coordinator
```

Terminal 2 — worker:

```bash
export ATLAS_COORDINATOR=localhost:50051
export ATLAS_EXECUTOR="$(pwd)/executor/atlas_executor.py"
export ATLAS_PYTHON=python3
./worker/build/atlas_worker
```

Terminal 3 — submit work:

```python
from atlas import experiment

@experiment(cpu=1, memory="512MB")
def simulate(seed, scale):
    return seed * scale

run = simulate.submit(seeds=range(10), scale=2)
print(run.wait())
```

### Docker Compose

```bash
docker compose up --build
```

Postgres is required for durable state; MinIO is reserved for Phase 3 artifacts.

## Repository layout

| Path | Role |
|------|------|
| `proto/` | gRPC contracts (source of truth) |
| `coordinator/` | Go control plane — jobs, scheduling, leases |
| `worker/` | C++20 runtime — poll, isolate, execute, report |
| `executor/` | Python task runner (child process) |
| `sdk/python/` | Research SDK (`@experiment`) |
| `docs/` | Architecture & design notes |

## Design principles

1. **Correctness first** — no optimizations without a failing or measured need.
2. **Isolation** — user code never runs in the worker process.
3. **Explicit leases** — assignment is a lease; reclaim is Phase 2 hardened.
4. **Resource-aware scheduling** — tasks only land on workers with free capacity.
5. **Reproducibility hooks** — every task carries payload + params; Phase 3 seals datasets.

## Phase roadmap

| Phase | Status | Focus |
|-------|--------|--------|
| **1** | **in progress** | Repo, coordinator, worker, FIFO/priority scheduling, SDK |
| 2 | next | Heartbeat liveness, retries, lease reclaim daemon |
| 3 | planned | Checkpoints, datasets, aggregation, MinIO |
| 4 | planned | Dashboard, Prometheus, Grafana |
| 5 | planned | Benchmarks, optimization, hardening |

See [docs/architecture.md](docs/architecture.md) and [docs/phase1.md](docs/phase1.md).

## Testing

```bash
cd coordinator && go test ./...
cd sdk/python && pytest -q
ctest --test-dir worker/build --output-on-failure
```

## License

MIT
