#include "atlas/executor.hpp"

#include <cassert>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <string>

namespace fs = std::filesystem;

static std::vector<std::byte> StrBytes(const std::string& s) {
  std::vector<std::byte> out(s.size());
  for (size_t i = 0; i < s.size(); ++i) {
    out[i] = static_cast<std::byte>(static_cast<unsigned char>(s[i]));
  }
  return out;
}

int main() {
  // Build a tiny inline "executor" script that ignores payload and succeeds.
  fs::path dir = fs::temp_directory_path() / "atlas-worker-test";
  fs::create_directories(dir);
  fs::path script = dir / "fake_executor.py";
  {
    std::ofstream out(script);
    out << "import sys, json\n"
           "open(sys.argv[3],'wb').write(b'ok')\n"
           "open(sys.argv[3]+'.json','w').write(json.dumps({'ok': True, 'error': ''}))\n";
  }

  atlas::ExecRequest req;
  req.task_id = "t-test";
  req.payload = StrBytes("x");
  req.params = StrBytes("y");
  req.python = "python3";
  req.executor_script = script.string();

  auto res = atlas::ExecutePythonTask(req);
  if (!res.success) {
    std::cerr << "expected success, got: " << res.error << "\n";
    return 1;
  }
  if (res.output.empty()) {
    std::cerr << "empty output\n";
    return 1;
  }
  std::cout << "executor_test ok runtime_ms=" << res.runtime_ms << "\n";
  return 0;
}
