import json
import os
from datetime import datetime, timezone

import mysql.connector


def connect():
    return mysql.connector.connect(
        user=os.environ["MYSQL_USER"], password=os.environ["MYSQL_PASSWORD"],
        host=os.getenv("MYSQL_HOST", "127.0.0.1"),
        unix_socket=os.getenv("MYSQL_SOCKET"), database="arena", connection_timeout=5)


def save(db, e):
    key = e["id"]
    started = datetime.fromisoformat(e["started"]).astimezone(timezone.utc).replace(tzinfo=None)
    with db.cursor() as cur:
        cur.execute("SELECT id FROM experiments WHERE id=%s", (key,))
        if cur.fetchone():
            return
        cur.execute("INSERT INTO experiments VALUES (%s,%s,%s,%s,%s,%s)",
                    (key, e["scenario"], started, e["duration_ms"], e["verdict"], json.dumps(e)))
        cur.executemany("INSERT INTO faults VALUES (%s,%s,%s,%s,%s,%s)",
                        [(key, i, f["at_ms"], f["action"], f["node"], f["amount"])
                         for i, f in enumerate(e["faults"] or [])])
        cur.executemany("INSERT INTO operations VALUES (%s,%s,%s,%s,%s,%s,%s,%s)",
                        [(key, o["command"]["id"], o["start"], o["finish"], o["command"]["op"],
                          json.dumps(o["command"]), json.dumps(o["result"]), o["known"])
                         for o in e["operations"] or []])
        cur.executemany("INSERT INTO node_metrics VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)",
                        [(key, s["at_ms"], n["id"], n["up"], n["paused"], n["role"],
                          n["term"], n["commit"], n["lag"], s["latency_ms"])
                         for s in e["samples"] or [] for n in s["nodes"]])
    db.commit()


def recent(db):
    with db.cursor() as cur:
        cur.execute("SELECT document FROM experiments ORDER BY started DESC LIMIT 50")
        return [json.loads(row[0]) for row in cur.fetchall()]
