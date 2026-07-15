#include "atlas/worker.hpp"

#include "atlas/executor.hpp"

#include <algorithm>
#include <atomic>
#include <chrono>
#include <cstddef>
#include <csignal>
#include <iostream>
#include <memory>
#include <string>
#include <thread>
#include <vector>

#include <grpcpp/grpcpp.h>

#include "atlas/v1/coordinator.grpc.pb.h"

namespace atlas {
namespace {

std::atomic<bool> g_running{true};

void HandleSignal(int) { g_running = false; }

std::vector<std::byte> ToBytes(const std::string& s) {
  std::vector<std::byte> out(s.size());
  for (size_t i = 0; i < s.size(); ++i) {
    out[i] = static_cast<std::byte>(static_cast<unsigned char>(s[i]));
  }
  return out;
}

std::string FromBytes(const std::vector<std::byte>& b) {
  std::string s(b.size(), '\0');
  for (size_t i = 0; i < b.size(); ++i) {
    s[i] = static_cast<char>(b[i]);
  }
  return s;
}

}  // namespace

Worker::Worker(Config cfg) : cfg_(std::move(cfg)) {}

int Worker::Run() {
  signal(SIGINT, HandleSignal);
  signal(SIGTERM, HandleSignal);

  auto channel = grpc::CreateChannel(cfg_.coordinator, grpc::InsecureChannelCredentials());
  auto stub = atlas::v1::WorkerService::NewStub(channel);

  atlas::v1::RegisterRequest reg;
  auto* caps = reg.mutable_capabilities();
  caps->set_worker_id(cfg_.worker_id);
  caps->set_hostname(cfg_.hostname);
  caps->set_cpu(cfg_.cpu);
  caps->set_memory_bytes(cfg_.memory_bytes);
  caps->set_gpu(cfg_.gpu);
  caps->set_architecture(cfg_.architecture);

  atlas::v1::RegisterResponse reg_resp;
  {
    grpc::ClientContext ctx;
    auto st = stub->Register(&ctx, reg, &reg_resp);
    if (!st.ok()) {
      std::cerr << "register failed: " << st.error_message() << "\n";
      return 1;
    }
  }
  cfg_.worker_id = reg_resp.worker_id();
  const auto heartbeat_ms = reg_resp.heartbeat_interval_ms() > 0
                                ? reg_resp.heartbeat_interval_ms()
                                : 5000;
  std::cout << "registered worker_id=" << cfg_.worker_id << "\n";

  int32_t free_cpu = cfg_.cpu;
  int64_t free_mem = cfg_.memory_bytes;
  int32_t free_gpu = cfg_.gpu;
  std::vector<std::string> running;

  auto last_hb = std::chrono::steady_clock::now() - std::chrono::hours(1);

  while (g_running) {
    const auto now = std::chrono::steady_clock::now();
    if (now - last_hb >= std::chrono::milliseconds(heartbeat_ms)) {
      atlas::v1::HeartbeatRequest hb;
      hb.set_worker_id(cfg_.worker_id);
      hb.set_free_cpu(free_cpu);
      hb.set_free_memory_bytes(free_mem);
      hb.set_free_gpu(free_gpu);
      for (const auto& id : running) {
        hb.add_running_task_ids(id);
      }
      atlas::v1::HeartbeatResponse hb_resp;
      grpc::ClientContext ctx;
      auto st = stub->Heartbeat(&ctx, hb, &hb_resp);
      if (!st.ok()) {
        std::cerr << "heartbeat failed: " << st.error_message() << "\n";
      }
      last_hb = now;
    }

    atlas::v1::PollTaskRequest poll;
    poll.set_worker_id(cfg_.worker_id);
    poll.set_max_tasks(cfg_.poll_max_tasks);

    atlas::v1::PollTaskResponse poll_resp;
    {
      grpc::ClientContext ctx;
      auto st = stub->PollTask(&ctx, poll, &poll_resp);
      if (!st.ok()) {
        std::cerr << "poll failed: " << st.error_message() << "\n";
        std::this_thread::sleep_for(std::chrono::milliseconds(500));
        continue;
      }
    }

    if (poll_resp.tasks_size() == 0) {
      std::this_thread::sleep_for(std::chrono::milliseconds(200));
      continue;
    }

    for (const auto& task : poll_resp.tasks()) {
      free_cpu -= task.resources().cpu();
      free_mem -= task.resources().memory_bytes();
      free_gpu -= task.resources().gpu();
      running.push_back(task.task_id());

      {
        atlas::v1::ReportTaskStartRequest start;
        start.set_worker_id(cfg_.worker_id);
        start.set_task_id(task.task_id());
        start.set_lease_id(task.lease_id());
        atlas::v1::ReportTaskStartResponse start_resp;
        grpc::ClientContext ctx;
        stub->ReportTaskStart(&ctx, start, &start_resp);
      }

      ExecRequest ereq;
      ereq.task_id = task.task_id();
      ereq.payload = ToBytes(task.payload().blob());
      ereq.params = ToBytes(task.params());
      ereq.python = cfg_.python;
      ereq.executor_script = cfg_.executor_script;

      std::cout << "executing task_id=" << task.task_id() << "\n";
      ExecResult eres = ExecutePythonTask(ereq);

      // SDK expects pickle.dumps(value). The executor wrote a dict envelope;
      // extract value on the coordinator side... Phase 1: pass envelope through
      // and let the SDK unwrap {"ok", "value"}.
      atlas::v1::ReportTaskCompleteRequest done;
      done.set_worker_id(cfg_.worker_id);
      done.set_task_id(task.task_id());
      done.set_lease_id(task.lease_id());
      auto* tr = done.mutable_result();
      tr->set_success(eres.success);
      tr->set_runtime_ms(eres.runtime_ms);
      if (eres.success) {
        tr->set_output(FromBytes(eres.output));
      } else {
        tr->set_error(eres.error);
      }
      atlas::v1::ReportTaskCompleteResponse done_resp;
      grpc::ClientContext ctx;
      auto st = stub->ReportTaskComplete(&ctx, done, &done_resp);
      if (!st.ok()) {
        std::cerr << "complete failed: " << st.error_message() << "\n";
      }

      free_cpu += task.resources().cpu();
      free_mem += task.resources().memory_bytes();
      free_gpu += task.resources().gpu();
      running.erase(std::remove(running.begin(), running.end(), task.task_id()),
                    running.end());
    }
  }

  std::cout << "worker shutting down\n";
  return 0;
}

}  // namespace atlas
