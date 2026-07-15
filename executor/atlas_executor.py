#!/usr/bin/env python3
"""Isolated task executor invoked by the C++ worker.

Protocol (argv):
  atlas_executor.py <payload_path> <params_path> <result_path>

Writes:
  result_path          — pickle {"ok", "value"|"error"} for the SDK
  result_path + ".json"— tiny status for the C++ worker (no pickle parsing)
"""

from __future__ import annotations

import json
import pickle
import sys
import traceback


def main() -> int:
    if len(sys.argv) != 4:
        print("usage: atlas_executor.py <payload> <params> <result>", file=sys.stderr)
        return 2

    payload_path, params_path, result_path = sys.argv[1:4]
    json_path = result_path + ".json"

    def write_status(ok: bool, error: str = "") -> None:
        with open(json_path, "w", encoding="utf-8") as f:
            json.dump({"ok": ok, "error": error}, f)

    try:
        try:
            import cloudpickle as ser
        except ImportError:
            ser = pickle  # type: ignore[assignment]

        with open(payload_path, "rb") as f:
            fn = ser.loads(f.read())
        with open(params_path, "rb") as f:
            params = pickle.loads(f.read())
        if not isinstance(params, dict):
            raise TypeError(f"params must be dict, got {type(params)}")

        value = fn(**params)
        with open(result_path, "wb") as f:
            pickle.dump({"ok": True, "value": value}, f, protocol=pickle.HIGHEST_PROTOCOL)
        write_status(True)
        return 0
    except Exception as exc:  # noqa: BLE001 — boundary: always report
        err = f"{type(exc).__name__}: {exc}"
        with open(result_path, "wb") as f:
            pickle.dump(
                {"ok": False, "error": err, "traceback": traceback.format_exc()},
                f,
                protocol=pickle.HIGHEST_PROTOCOL,
            )
        write_status(False, err)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
