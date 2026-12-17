"""Run with a separate user granted CREATE TEMPORARY TABLES."""
import statistics
import time

from analytics.storage import connect


def measure(cur):
    query = "SELECT COUNT(*) FROM bench WHERE experiment=%s AND finish_ns BETWEEN %s AND %s AND known"
    args = (37, 100, 199)
    cur.execute("EXPLAIN " + query, args)
    plan = cur.fetchone()
    times = []
    for i in range(22):
        start = time.perf_counter_ns()
        cur.execute(query, args)
        if cur.fetchone()[0] != 100:
            raise RuntimeError("unexpected row count")
        if i >= 2:
            times.append((time.perf_counter_ns() - start) / 1e6)
    print(f"access={plan[4]} key={plan[6]} median_ms={statistics.median(times):.4f}")


with connect() as db, db.cursor() as cur:
    print("MySQL", db.server_info)
    cur.execute("CREATE TEMPORARY TABLE bench (experiment INT, finish_ns BIGINT, known BOOLEAN)")
    for i in range(100):
        cur.executemany("INSERT INTO bench VALUES (%s,%s,%s)", [(i, j, True) for j in range(1000)])
    measure(cur)
    cur.execute("CREATE INDEX completion ON bench (experiment, finish_ns, known)")
    measure(cur)
