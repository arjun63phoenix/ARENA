"""Exercise real process death, log compaction and durable request IDs."""
import json
import os
import secrets
import subprocess
import tempfile
import time
import unittest
import urllib.error
import urllib.request

from ports import free_ports

PEERS = [f"http://127.0.0.1:{p}" for p in free_ports(3)]
WAIT = 60  # upper bound only; passing runs return as soon as ready
TOKEN = secrets.token_hex(32)


def call(i, path, body=None):
    req = urllib.request.Request(PEERS[i] + path,
                                 None if body is None else json.dumps(body).encode(),
                                 {"Authorization": "Bearer " + TOKEN,
                                  "Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=10) as response:
        return json.load(response)


def wait_for(check):
    end = time.monotonic() + WAIT
    while time.monotonic() < end:
        for i in range(3):
            try:
                if check(i, call(i, "/status")):
                    return i
            except (urllib.error.URLError, ConnectionError, TimeoutError):
                continue
        time.sleep(.05)
    raise AssertionError("cluster did not converge")


def kv(body):
    """Send to the current leader, retrying. Request IDs make this safe."""
    end = time.monotonic() + WAIT
    while True:
        i = wait_for(lambda _, s: s["role"] == "leader")
        try:
            return call(i, "/kv", body)
        except (urllib.error.URLError, ConnectionError, TimeoutError) as err:
            if getattr(err, "code", 503) != 503 or time.monotonic() > end:
                raise
            time.sleep(.05)


class Failover(unittest.TestCase):
    def test_committed_and_deduplicated(self):
        with tempfile.TemporaryDirectory() as root:
            children = {}

            def start(i):
                children[i] = subprocess.Popen(
                    [os.getenv("RAFTKV", "./bin/raftkv"), "-id", str(i),
                     "-dir", f"{root}/{i}", "-peers", ",".join(PEERS)],
                    env=dict(os.environ, ARENA_TOKEN=TOKEN))

            def stop(i):
                proc = children.pop(i)
                proc.kill()
                proc.wait(timeout=30)

            def leader():
                return wait_for(lambda _, s: s["role"] == "leader")

            try:
                for i in range(3):
                    start(i)
                old = leader()
                cas = dict(id="once", op="cas", key="count", expect="", value="1")
                self.assertTrue(kv(cas)["ok"])
                for j in range(70):
                    self.assertTrue(kv(dict(
                        id=f"w{j}", op="write", key=f"k{j}", value=str(j)))["ok"])
                old = leader()
                stop(old)
                new = leader()
                self.assertNotEqual(old, new)
                print(f"Killed leader {old}, elected {new}", flush=True)
                for j in range(70):
                    self.assertEqual(kv(dict(
                        id=f"r{j}", op="read", key=f"k{j}"))["value"], str(j))
                self.assertTrue(kv(cas)["ok"])
                commit = call(new, "/status")["commit"]
                start(old)
                wait_for(lambda i, s: i == old and s["commit"] >= commit)
                for i in range(3):
                    stop(i)
                for i in range(3):
                    start(i)
                self.assertTrue(kv(cas)["ok"])
                self.assertEqual(kv(dict(
                    id="final", op="read", key="k69"))["value"], "69")
                print("70/70 writes recovered, snapshot catch-up and cold retry OK")
            finally:
                for i in list(children):
                    stop(i)


if __name__ == "__main__":
    unittest.main()
