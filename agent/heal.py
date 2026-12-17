"""Local runbook. Run separately from unassisted fault experiments."""
import json
import time
from pathlib import Path
from urllib.error import URLError

from analytics.model import point, predict
from labclient import api


def watch():
    previous = None
    misses = [0, 0, 0]
    stable = 0
    last_restart = [0.0] * 3
    model_file = Path("results/model.json")
    while True:
        try:
            state = api("status")
            latency, lag, lost = point(state)
            risk = state["risk"]
            if model_file.exists():
                model = json.loads(model_file.read_text())
                old_latency, old_lag = previous or (latency, lag)
                risk = predict(model, [latency, lag, latency - old_latency, lag - old_lag])
                api("risk", {"risk": risk})
            previous = latency, lag
            for n in state["nodes"]:
                i = n["id"]
                misses[i] = 0 if n["up"] else misses[i] + 1
                if misses[i] >= 3 and time.monotonic() - last_restart[i] > 5:
                    last_restart[i] = time.monotonic()
                    api("heal", {"node": i})
                    api("alert", {"message": f"Recovery requested for node {i}"})
            hot = lost or risk >= .7
            stable = stable + 1 if not lost and risk < .4 else 0
            if hot and not state["shed"]:
                api("shed", {"enabled": True})
                api("alert", {"message": "Load reduced: majority unavailable or high risk"})
            elif stable >= 10 and state["shed"]:
                api("shed", {"enabled": False})
                api("alert", {"message": "Stable majority: normal load restored"})
        except (URLError, ConnectionError, TimeoutError) as err:
            print("Controller operation failed:", err, flush=True)
            stable = 0
            time.sleep(1)
        time.sleep(.1)


if __name__ == "__main__":
    watch()
