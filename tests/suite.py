"""Start an isolated lab and check exported histories with the CLI."""
import json
import os
import secrets
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

from ports import free_ports

TOKEN = secrets.token_hex(32)


def api(base, path, data=None):
    req = urllib.request.Request(
        base + path,
        None if data is None else json.dumps(data).encode(),
        {"Authorization": "Bearer " + TOKEN, "Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=15) as res:
        return json.load(res)


def run(build, scenario, expected):
    port, *nodes = free_ports(4)
    base = f"http://127.0.0.1:{port}/"
    peers = ",".join(f"http://127.0.0.1:{p}" for p in nodes)
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as directory:
        proc = subprocess.Popen(
            ["bin/controller", "-dir", directory, "-bin", f"bin/{build}",
             "-addr", f"127.0.0.1:{port}", "-peers", peers],
            env=dict(os.environ, LAB_TOKEN=TOKEN, ARENA_TOKEN=secrets.token_hex(32)))
        try:
            deadline = time.monotonic() + 90
            while time.monotonic() < deadline:
                if proc.poll() is not None:
                    raise RuntimeError("lab failed to start")
                try:
                    if api(base, "status")["leader"] >= 0:
                        break
                except (urllib.error.URLError, ConnectionError, TimeoutError):
                    pass  # controller still starting
                time.sleep(.1)
            else:
                raise TimeoutError("no leader")
            job = api(base, "run", {"scenario": scenario})
            deadline = time.monotonic() + 180
            while time.monotonic() < deadline:
                time.sleep(.1)
                if not api(base, "status")["running"]:
                    break
            else:
                raise TimeoutError("experiment hung")
            result = api(base, "result")
            if result["id"] != job["id"]:
                raise RuntimeError("wrong experiment")
            raw = json.dumps(result).encode()
            check = subprocess.run(["bin/check"], input=raw, capture_output=True)
            checked = json.loads(check.stdout)
            print(build, scenario, result["verdict"], len(result["operations"]),
                  "operations,", len(checked["offending"] or []), "witness calls", flush=True)
            Path("results/latest").mkdir(parents=True, exist_ok=True)
            Path(f"results/latest/{build}-{scenario}.json").write_bytes(raw)
            # Recovery: a known reply after the first scheduled heal.
            healed = next((f["at_ms"] for f in result["faults"] or []
                          if f["action"] == "heal"), float("inf")) * 1_000_000
            if (result["verdict"] != expected or checked["verdict"] != expected
                    or check.returncode != int(expected != "PASS")
                    or (expected == "FAIL" and not checked["offending"])
                    or not any(o["known"] and o["finish"] > healed
                               for o in result["operations"])):
                raise RuntimeError(result["error"] or "unexpected checker outcome or no recovery")
        finally:
            proc.terminate()
            proc.wait(timeout=30)
            time.sleep(.3)


if __name__ == "__main__":
    run("buggy", "failover", "FAIL")
    run("raftkv", "failover", "PASS")
    run("raftkv", "quorum", "PASS")
