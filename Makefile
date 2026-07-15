# Atlas — distributed compute for computational research
#
# Phase 1 targets a correct submit → schedule → execute → collect loop.
# Later phases add fault tolerance depth, datasets, and observability.

.PHONY: help proto coordinator worker sdk test up down fmt lint

help:
	@echo "Targets:"
	@echo "  proto         Generate gRPC stubs (Go, Python, C++)"
	@echo "  coordinator   Build the Go coordinator binary"
	@echo "  worker        Build the C++ worker binary"
	@echo "  sdk           Install the Python SDK (editable)"
	@echo "  test          Run unit + integration tests"
	@echo "  up            docker compose up (postgres + minio + services)"
	@echo "  down          docker compose down"

PROTO_DIR := proto
GO_OUT    := gen/go
PY_OUT    := sdk/python/atlas/_proto
CPP_OUT   := worker/generated

proto:
	@mkdir -p $(GO_OUT) $(PY_OUT) $(CPP_OUT)
	bash scripts/generate_protos.sh

coordinator:
	cd coordinator && go build -o bin/coordinator ./cmd/coordinator

worker:
	cmake -S worker -B worker/build -DCMAKE_BUILD_TYPE=Release
	cmake --build worker/build -j

sdk:
	pip install -e "./sdk/python[dev]"

test:
	cd coordinator && go test ./...
	cd sdk/python && python -m pytest -q
	@if [ -d worker/build ]; then ctest --test-dir worker/build --output-on-failure; fi

up:
	docker compose up --build -d

down:
	docker compose down -v

fmt:
	cd coordinator && gofmt -w .
	cd sdk/python && ruff format atlas tests || true
