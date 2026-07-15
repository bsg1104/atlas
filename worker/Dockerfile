# syntax=docker/dockerfile:1
FROM ubuntu:24.04 AS build

RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    build-essential cmake pkg-config \
    protobuf-compiler-grpc libgrpc++-dev libprotobuf-dev \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY proto /src/proto
COPY worker /src/worker

# Regenerate C++ stubs against the image's protoc/grpc versions.
RUN mkdir -p /src/worker/generated && \
    protoc -I /src/proto \
      --cpp_out=/src/worker/generated \
      --grpc_out=/src/worker/generated \
      --plugin=protoc-gen-grpc=`which grpc_cpp_plugin` \
      /src/proto/atlas/v1/*.proto

WORKDIR /src/worker/build
RUN cmake .. -DCMAKE_BUILD_TYPE=Release -DATLAS_BUILD_TESTS=OFF \
 && cmake --build . -j$(nproc)

FROM ubuntu:24.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    libgrpc++1.51t64 libprotobuf32t64 python3 python3-cloudpickle \
    && rm -rf /var/lib/apt/lists/* || \
    apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    libgrpc++1.51 libprotobuf32 python3 python3-pip \
    && pip3 install --break-system-packages cloudpickle \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /src/worker/build/atlas_worker /usr/local/bin/atlas_worker
COPY executor/atlas_executor.py /opt/atlas/executor/atlas_executor.py
ENV ATLAS_EXECUTOR=/opt/atlas/executor/atlas_executor.py
ENV ATLAS_PYTHON=python3
ENTRYPOINT ["atlas_worker"]
