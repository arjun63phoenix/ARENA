"""Fit on sampled histories. The target is loss of a reachable majority."""
import math

import pandas as pd
from sklearn.ensemble import IsolationForest
from sklearn.linear_model import LogisticRegression
from sklearn.preprocessing import StandardScaler

FEATURES = ["latency_ms", "lag", "latency_delta", "lag_delta"]


def point(s):
    active = [n for n in s["nodes"] if n["up"] and not n["paused"]]
    high = max((n["commit"] for n in active), default=0)
    lag = max((max(n["lag"], high - n["commit"]) for n in active), default=0)
    return s["latency_ms"], lag, len(active) < 2


def features(samples):
    df = pd.DataFrame([point(s) for s in samples], columns=["latency_ms", "lag", "lost"])
    df["at_ms"] = [s["at_ms"] for s in samples]
    df["latency_delta"] = df.latency_ms.diff().fillna(0)
    df["lag_delta"] = df.lag.diff().fillna(0)
    df["future_loss"] = df.lost.shift(-5)
    return df


def train(experiments):
    frames = [features(e["samples"]) for e in experiments if e["verdict"] == "PASS" and e["samples"]]
    if not frames:
        return None
    rows = pd.concat(frames).dropna()
    if rows.future_loss.nunique() < 2:
        return None
    scaler = StandardScaler()
    x = scaler.fit_transform(rows[FEATURES])
    fit = LogisticRegression().fit(x, rows.future_loss.astype(int))
    return dict(mean=scaler.mean_.tolist(), scale=scaler.scale_.tolist(),
                coef=fit.coef_[0].tolist(), intercept=float(fit.intercept_[0]), rows=len(rows))


def predict(model, values):
    z = model["intercept"] + sum(
        (v - m) / s * c for v, m, s, c in
        zip(values, model["mean"], model["scale"], model["coef"], strict=True))
    return 1 / (1 + math.exp(-max(-40, min(40, z))))


def score(e, model):
    frame = features(e["samples"])
    detector = IsolationForest(random_state=7, contamination="auto")
    frame["anomaly"] = detector.fit_predict(frame[FEATURES]) == -1
    if model:
        frame["risk"] = [predict(model, v) for v in frame[FEATURES].values]
    return frame
