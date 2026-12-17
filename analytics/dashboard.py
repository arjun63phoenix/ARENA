import pandas as pd
import streamlit as st

from analytics.model import score, train
from analytics.report import metrics
from analytics.storage import connect, recent

st.set_page_config(page_title="ARENA • experiments", layout="wide")
st.title("ARENA / Experiments")
with connect() as db:
    runs = recent(db)
if not runs:
    st.info("Run a scenario and import its history to see results.")
    st.stop()
e = st.selectbox("Experiment", runs, format_func=lambda r: f'{r["started"]}  ·  {r["scenario"]}  ·  {r["verdict"]}')
ops, summary = metrics(e)
for col, key in zip(st.columns(4), ("completed", "p50_ms", "p95_ms", "p99_ms")):
    col.metric(key.replace("_", " ").upper(), summary[key])
left, right = st.columns([2, 1])
left.subheader("Client latency by completion time (ms)")
left.scatter_chart(ops, x="finish_ms", y="latency_ms")
right.subheader("Election time (ms)")
if summary["elections_ms"]:
    right.bar_chart(pd.Series(summary["elections_ms"], name="ms"))
else:
    right.caption("No leader kill recorded.")
st.subheader("Throughput during faults")
st.dataframe(summary["windows"])
if e["samples"]:
    frame = score(e, train(runs))
    st.subheader("Anomalies and quorum risk")
    st.caption("In-sample estimates for five polls ahead. Requires both majority states.")
    if "risk" in frame:
        st.line_chart(frame, x="at_ms", y="risk")
    st.dataframe(frame.loc[frame.anomaly])
if e["error"] or e["offending"]:
    st.error(e["error"] or "Inconsistent history")
    st.json(e["offending"])
