cmake_minimum_required(VERSION 3.20)
project(atlas_worker LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

option(ATLAS_BUILD_TESTS "Build worker unit tests" ON)

# Prefer an explicit prefix (e.g. Anaconda) so Docker and laptops share one path.
if(DEFINED ENV{ATLAS_CMAKE_PREFIX})
  list(PREPEND CMAKE_PREFIX_PATH "$ENV{ATLAS_CMAKE_PREFIX}")
endif()

# Find gRPC first — its config pulls Protobuf. Calling find_package(Protobuf)
# beforehand against Anaconda's split export set causes duplicate-target errors.
find_package(gRPC CONFIG REQUIRED)
find_package(Protobuf REQUIRED)
find_package(Threads REQUIRED)

set(PROTO_DIR ${CMAKE_SOURCE_DIR}/../proto)
set(GEN_DIR ${CMAKE_SOURCE_DIR}/generated)

set(PROTO_SRCS
  ${GEN_DIR}/atlas/v1/common.pb.cc
  ${GEN_DIR}/atlas/v1/coordinator.pb.cc
  ${GEN_DIR}/atlas/v1/common.grpc.pb.cc
  ${GEN_DIR}/atlas/v1/coordinator.grpc.pb.cc
)

# Protos may have been generated flat (scripts/generate_protos.sh) or nested.
if(NOT EXISTS ${GEN_DIR}/atlas/v1/common.pb.cc)
  set(PROTO_SRCS
    ${GEN_DIR}/common.pb.cc
    ${GEN_DIR}/coordinator.pb.cc
    ${GEN_DIR}/common.grpc.pb.cc
    ${GEN_DIR}/coordinator.grpc.pb.cc
  )
  set(PROTO_INCLUDE ${GEN_DIR})
else()
  set(PROTO_INCLUDE ${GEN_DIR})
endif()

add_library(atlas_proto ${PROTO_SRCS})
target_include_directories(atlas_proto PUBLIC ${PROTO_INCLUDE} ${Protobuf_INCLUDE_DIRS})
target_link_libraries(atlas_proto PUBLIC protobuf::libprotobuf gRPC::grpc++)

add_executable(atlas_worker
  src/main.cpp
  src/worker.cpp
  src/executor.cpp
  src/config.cpp
)
target_include_directories(atlas_worker PRIVATE ${CMAKE_SOURCE_DIR}/include)
target_link_libraries(atlas_worker PRIVATE atlas_proto gRPC::grpc++ Threads::Threads)

if(ATLAS_BUILD_TESTS)
  enable_testing()
  add_executable(worker_tests tests/executor_test.cpp src/executor.cpp src/config.cpp)
  target_include_directories(worker_tests PRIVATE ${CMAKE_SOURCE_DIR}/include)
  target_link_libraries(worker_tests PRIVATE Threads::Threads)
  add_test(NAME worker_tests COMMAND worker_tests)
endif()

install(TARGETS atlas_worker RUNTIME DESTINATION bin)
