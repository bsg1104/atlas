"""Unit tests that do not require a live coordinator."""

from atlas.experiment import expand_param_grid, _parse_memory, experiment


def test_parse_memory():
    assert _parse_memory("8GB") == 8 << 30
    assert _parse_memory("512MB") == 512 << 20
    assert _parse_memory(1024) == 1024


def test_expand_param_grid_cartesian():
    grid = expand_param_grid({"seeds": range(2), "scale": 3})
    assert grid == [
        {"seed": 0, "scale": 3, "_task_key": "seed=0"},
        {"seed": 1, "scale": 3, "_task_key": "seed=1"},
    ]


def test_expand_scalar_only():
    assert expand_param_grid({"x": 1}) == [{"x": 1}]


def test_experiment_local_call():
    @experiment(cpu=1, memory="1GB")
    def add(a, b):
        return a + b

    assert add(2, 3) == 5
    assert add.spec.cpu == 1
