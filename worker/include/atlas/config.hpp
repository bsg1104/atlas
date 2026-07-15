#pragma once

#include <cstdint>
#include <string>

namespace atlas {

struct Config {
  std::string coordinator = "localhost:50051";
  std::string worker_id;  // empty => coordinator assigns
  std::string hostname;
  int32_t cpu = 4;
  int64_t memory_bytes = 8LL << 30;
  int32_t gpu = 0;
  std::string architecture = "unknown";
  std::string python = "python3";
  std::string executor_script;  // path to atlas_executor.py
  int poll_max_tasks = 1;
};

Config LoadConfigFromEnv();

}  // namespace atlas
