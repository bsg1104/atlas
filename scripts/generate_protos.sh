#!/usr/bin/env bash
# Generate gRPC stubs for Go, Python, and (optionally) C++.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PROTO_PATH="proto"
GO_OUT="gen/go"
PY_OUT="sdk/python/atlas/_proto"
CPP_OUT="worker/generated"

mkdir -p "$GO_OUT" "$PY_OUT" "$CPP_OUT"

if ! command -v protoc >/dev/null 2>&1; then
  echo "error: protoc not found. Install protobuf compiler." >&2
  exit 1
fi

# --- Go ---
if command -v protoc-gen-go >/dev/null 2>&1 && command -v protoc-gen-go-grpc >/dev/null 2>&1; then
  protoc \
    -I "$PROTO_PATH" \
    --go_out="$GO_OUT" --go_opt=paths=source_relative \
    --go-grpc_out="$GO_OUT" --go-grpc_opt=paths=source_relative \
    "$PROTO_PATH"/atlas/v1/*.proto
  echo "generated Go stubs → $GO_OUT"
else
  echo "warn: protoc-gen-go / protoc-gen-go-grpc missing; skipping Go codegen" >&2
fi

# --- Python ---
PYTHON="${ATLAS_PYTHON:-}"
if [[ -z "$PYTHON" ]]; then
  if command -v python3 >/dev/null 2>&1; then
    PYTHON=python3
  fi
fi
# Prefer Anaconda if present (common on research laptops).
if [[ -x /opt/anaconda3/bin/python3 ]]; then
  PYTHON=/opt/anaconda3/bin/python3
fi

if [[ -n "$PYTHON" ]]; then
  "$PYTHON" - <<'PY'
import pathlib, sys
try:
    from grpc_tools import protoc
except ImportError:
    print("warn: grpcio-tools missing; skipping Python codegen", file=sys.stderr)
    sys.exit(0)

root = pathlib.Path(".")
proto = root / "proto"
out = root / "sdk/python/atlas/_proto"
out.mkdir(parents=True, exist_ok=True)
(out / "__init__.py").write_text("")
(out / "atlas").mkdir(parents=True, exist_ok=True)
(out / "atlas" / "__init__.py").write_text("")
(out / "atlas" / "v1").mkdir(parents=True, exist_ok=True)
(out / "atlas" / "v1" / "__init__.py").write_text("")
args = [
    "protoc",
    f"-I{proto}",
    f"--python_out={out}",
    f"--grpc_python_out={out}",
    str(proto / "atlas/v1/common.proto"),
    str(proto / "atlas/v1/coordinator.proto"),
]
if protoc.main(args) != 0:
    sys.exit(1)
print(f"generated Python stubs → {out}")
PY

  "$PYTHON" - <<'PY'
from pathlib import Path
pkg = Path("sdk/python/atlas/_proto")
for path in pkg.rglob("*_pb2*.py"):
    text = path.read_text()
    new = text.replace("from atlas.v1", "from atlas._proto.atlas.v1")
    new = new.replace("import atlas.v1", "import atlas._proto.atlas.v1")
    if new != text:
        path.write_text(new)
PY
else
  echo "warn: no python3; skipping Python codegen" >&2
fi

# --- C++ (optional; worker CMake can also generate) ---
if command -v grpc_cpp_plugin >/dev/null 2>&1; then
  protoc \
    -I "$PROTO_PATH" \
    --cpp_out="$CPP_OUT" \
    --grpc_out="$CPP_OUT" \
    --plugin=protoc-gen-grpc="$(command -v grpc_cpp_plugin)" \
    "$PROTO_PATH"/atlas/v1/*.proto
  echo "generated C++ stubs → $CPP_OUT"
else
  echo "warn: grpc_cpp_plugin missing; C++ codegen deferred to CMake" >&2
fi

echo "done."
