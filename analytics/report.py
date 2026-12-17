import argparse
import json
import time
from pathlib import Path
from urllib.error import URLError

import matplotlib.pyplot as plt
import pandas as pd

from analytics.model import score, train
from analytics.storage import connect, recent, save
from labclient import api


def metrics(e):
    ops = pd.DataFrame([dict(finish_ms=o["finish"] / 1e6,
                             latency_ms=(o["finish"] - o["start"]) / 1e6)
                        for o in e["operations"] or [] if o["known"]],
                       columns=["finish_ms", "latency_ms"]).astype(float)
    summary = {f"p{p}_ms": round(float(ops.latency_ms.quantile(p / 100)), 2)
               if len(ops) else None for p in (50, 95, 99)}
    summary["completed"] = len(ops)
    summary["elections_ms"] = []
    summary["windows"] = []
    faults = e["faults"] or []
    begin = 0
    active = []
    for f in [*faults, dict(at_ms=e["duration_ms"], action="end")]:
        end = f["at_ms"]
        if end > begin:
            count = int(((ops.finish_ms >= begin) & (ops.finish_ms < end)).sum())
            summary["windows"].append(dict(start_ms=begin, end_ms=end,
                                           faults="+".join(active) or "baseline",
                                           ops_s=round(1000 * count / (end - begin), 2)))
        if f["action"] == "kill_leader":
            recovery = next((s["at_ms"] - end for s in e["samples"] or []
                             if s["at_ms"] >= end and s["leader"] not in (-1, f["node"])), None)
            summary["elections_ms"].append(recovery)
        if f["action"] == "heal":
            active.clear()
        else:
            active.append(f["action"])
        begin = end
    return ops, summary


def chart(e, ops, summary, frame, path):
    fig, (lat, vote, risk) = plt.subplots(1, 3, figsize=(12, 3.7),
                                         width_ratios=[2, 1, 1.6], layout="constrained")
    fig.suptitle(f"ARENA   /   {e['scenario']}     •     {e['verdict']}", weight="bold")
    for ax in (lat, vote, risk):
        ax.spines[["right", "top"]].set_visible(False)
        ax.grid(axis="y", alpha=.18)
    for w in summary["windows"]:
        if w["faults"] != "baseline":
            lat.axvspan(w["start_ms"]/1000, w["end_ms"]/1000, color="#fff0cf")
    lat.scatter(ops.finish_ms / 1000, ops.latency_ms, s=8, color="#155e75")
    lat.set(title="Client latency (ms)", xlabel="Completion time (s)")
    times = summary["elections_ms"]
    if times:
        vote.bar([f"Kill {i+1}" for i in range(len(times))], [t or 0 for t in times], color="#ea8952")
        vote.bar_label(vote.containers[0], labels=[str(t) if t is not None else "unresolved" for t in times])
        vote.margins(y=.25)
    else:
        vote.text(.5, .5, "No leader kill", ha="center", transform=vote.transAxes)
    vote.set(title="Election (ms)")
    if "risk" in frame:
        risk.plot(frame.at_ms/1000, frame.risk, color="#155e75")
    else:
        risk.text(.5, .5, "Need both classes", ha="center", transform=risk.transAxes)
    risk.scatter(frame.loc[frame.anomaly, "at_ms"]/1000, [.96]*int(frame.anomaly.sum()),
                 color="#ea8952", marker="|", label="Anomaly")
    risk.set(title="Fitted risk • exploratory", xlabel="Sample time (s)", ylim=(0, 1))
    risk.legend(loc="center", frameon=False)
    fig.savefig(path, dpi=145)
    plt.close(fig)


def process(documents):
    with connect() as db:
        for e in documents:
            save(db, e)
        runs = recent(db)
    out = Path("results")
    out.mkdir(exist_ok=True)
    model = train(runs)
    if model:
        tmp = out / "model.tmp"
        tmp.write_text(json.dumps(model))
        tmp.replace(out / "model.json")
    for e in documents:
        ops, summary = metrics(e)
        prefix = out / e["id"]
        if not prefix.name.isalnum() or prefix.parent != out:
            raise ValueError("invalid experiment ID")
        if e["samples"]:
            frame = score(e, model)
            summary["anomalies"] = int(frame.anomaly.sum())
            chart(e, ops, summary, frame, prefix.with_suffix(".png"))
        prefix.with_suffix(".json").write_text(json.dumps(summary, indent=2))
        print(e["id"], e["scenario"], summary, flush=True)


def watch():
    previous = ""
    while True:
        try:
            state = api("status")
            if not state["running"] and state["id"] and state["id"] != previous:
                e = api("result")
                process([e])
                previous = e["id"]
        except (URLError, ConnectionError, TimeoutError) as err:
            print("controller unavailable:", err, flush=True)
        time.sleep(.5)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("files", nargs="*", type=Path)
    parser.add_argument("--watch", action="store_true")
    args = parser.parse_args()
    if args.watch:
        watch()
    else:
        process([json.loads(f.read_text()) for f in args.files] or [api("result")])
