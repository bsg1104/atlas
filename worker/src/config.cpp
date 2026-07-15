#include "atlas/config.hpp"

#include <cstdlib>
#include <string>

namespace atlas {
namespace {

std::string EnvOr(const char* key, std::string def) {
  if (const char* v = std::getenv(key); v && *v) {
    return v;
  }
  return def;
}

int32_t EnvInt(const char* key, int32_t def) {
  if (const char* v = std::getenv(key); v && *v) {
    return static_cast<int32_t>(std::strtol(v, nullptr, 10));
  }
  return def;
}

int64_t EnvLong(const char* key, int64_t def) {
  if (const char* v = std::getenv(key); v && *v) {
    return static_cast<int64_t>(std::strtoll(v, nullptr, 10));
  }
  return def;
}

}  // namespace

Config LoadConfigFromEnv() {
  Config c;
  c.coordinator = EnvOr("ATLAS_COORDINATOR", "localhost:50051");
  c.worker_id = EnvOr("ATLAS_WORKER_ID", "");
  c.hostname = EnvOr("ATLAS_HOSTNAME", EnvOr("HOSTNAME", "atlas-worker"));
  c.cpu = EnvInt("ATLAS_WORKER_CPU", 4);
  c.memory_bytes = EnvLong("ATLAS_WORKER_MEMORY_BYTES", 8LL << 30);
  c.gpu = EnvInt("ATLAS_WORKER_GPU", 0);
  c.architecture = EnvOr("ATLAS_WORKER_ARCH",
#if defined(__aarch64__) || defined(__arm64__)
                          "arm64"
#elif defined(__x86_64__)
                          "x86_64"
#else
                          "unknown"
#endif
  );
  c.python = EnvOr("ATLAS_PYTHON", "python3");
  c.executor_script = EnvOr("ATLAS_EXECUTOR", "/opt/atlas/executor/atlas_executor.py");
  c.poll_max_tasks = EnvInt("ATLAS_POLL_MAX_TASKS", 1);
  return c;
}

}  // namespace atlas
