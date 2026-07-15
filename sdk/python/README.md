# Atlas research SDK

```python
from atlas import experiment

@experiment(cpu=2, memory="4GB")
def simulate(seed, config):
    return seed * config["scale"]

run = simulate.submit(seeds=range(100), config={"scale": 2})
print(run.wait())
```

Set `ATLAS_COORDINATOR` (default `localhost:50051`).
