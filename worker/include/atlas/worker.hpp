#pragma once

#include "atlas/config.hpp"

namespace atlas {

class Worker {
 public:
  explicit Worker(Config cfg);
  int Run();  // blocks until signal / fatal error

 private:
  Config cfg_;
};

}  // namespace atlas
