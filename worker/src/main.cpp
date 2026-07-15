#include "atlas/worker.hpp"
#include "atlas/config.hpp"

#include <iostream>

int main() {
  atlas::Config cfg = atlas::LoadConfigFromEnv();
  atlas::Worker worker(std::move(cfg));
  return worker.Run();
}
