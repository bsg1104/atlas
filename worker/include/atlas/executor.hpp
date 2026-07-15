#pragma once

#include <cstdint>
#include <string>
#include <vector>

namespace atlas {

struct ExecRequest {
  std::string task_id;
  std::vector<std::byte> payload;
  std::vector<std::byte> params;
  std::string python;
  std::string executor_script;
};

struct ExecResult {
  bool success = false;
  std::vector<std::byte> output;
  std::string error;
  int64_t runtime_ms = 0;
  int exit_code = -1;
};

// Runs the Python executor in a child process. The parent never imports
// user code — isolation is the whole point.
ExecResult ExecutePythonTask(const ExecRequest& req);

}  // namespace atlas
