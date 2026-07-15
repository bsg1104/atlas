#include "atlas/executor.hpp"

#include <chrono>
#include <filesystem>
#include <fstream>
#include <sstream>
#include <stdexcept>
#include <string>

#include <sys/wait.h>
#include <unistd.h>

namespace atlas {
namespace {

namespace fs = std::filesystem;

std::string WriteTemp(const fs::path& dir, const std::string& name,
                      const std::vector<std::byte>& data) {
  auto path = dir / name;
  std::ofstream out(path, std::ios::binary);
  if (!out) {
    throw std::runtime_error("failed to write " + path.string());
  }
  out.write(reinterpret_cast<const char*>(data.data()),
            static_cast<std::streamsize>(data.size()));
  return path.string();
}

struct ParsedResult {
  bool ok = false;
  std::string error;
  std::vector<std::byte> raw_file;
};

ParsedResult ReadResultFile(const std::string& path) {
  ParsedResult r;
  std::ifstream in(path, std::ios::binary);
  if (!in) {
    r.error = "missing result file";
    return r;
  }
  std::ostringstream ss;
  ss << in.rdbuf();
  const auto s = ss.str();
  r.raw_file.resize(s.size());
  for (size_t i = 0; i < s.size(); ++i) {
    r.raw_file[i] = static_cast<std::byte>(static_cast<unsigned char>(s[i]));
  }

  std::ifstream jin(path + ".json");
  if (!jin) {
    r.error = "missing status json";
    return r;
  }
  std::string line;
  std::getline(jin, line);
  r.ok = line.find("\"ok\": true") != std::string::npos ||
         line.find("\"ok\":true") != std::string::npos;
  if (!r.ok) {
    auto pos = line.find("\"error\":");
    if (pos != std::string::npos) {
      r.error = line.substr(pos);
    } else {
      r.error = "task failed";
    }
  }
  return r;
}

}  // namespace

ExecResult ExecutePythonTask(const ExecRequest& req) {
  using clock = std::chrono::steady_clock;
  ExecResult result;
  const auto start = clock::now();

  fs::path dir = fs::temp_directory_path() / ("atlas-" + req.task_id);
  std::error_code ec;
  fs::create_directories(dir, ec);

  try {
    const auto payload = WriteTemp(dir, "payload.bin", req.payload);
    const auto params = WriteTemp(dir, "params.bin", req.params);
    const auto out_path = (dir / "result.bin").string();

    pid_t pid = fork();
    if (pid < 0) {
      result.error = "fork failed";
      return result;
    }
    if (pid == 0) {
      execlp(req.python.c_str(), req.python.c_str(), req.executor_script.c_str(),
             payload.c_str(), params.c_str(), out_path.c_str(),
             static_cast<char*>(nullptr));
      _exit(127);
    }

    int status = 0;
    if (waitpid(pid, &status, 0) < 0) {
      result.error = "waitpid failed";
      fs::remove_all(dir, ec);
      return result;
    }
    result.exit_code = WIFEXITED(status) ? WEXITSTATUS(status) : -1;

    auto parsed = ReadResultFile(out_path);
    result.success = parsed.ok && result.exit_code == 0;
    result.output = std::move(parsed.raw_file);
    if (!result.success) {
      result.error = parsed.error.empty()
                         ? ("executor exit " + std::to_string(result.exit_code))
                         : parsed.error;
    }
  } catch (const std::exception& ex) {
    result.success = false;
    result.error = ex.what();
  }

  result.runtime_ms = std::chrono::duration_cast<std::chrono::milliseconds>(
                          clock::now() - start)
                          .count();
  fs::remove_all(dir, ec);
  return result;
}

}  // namespace atlas
