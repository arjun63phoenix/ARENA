# Completion query benchmark

Run `python -m db.benchmark` from the root with a separate bench account
granted CREATE TEMPORARY TABLES on arena.*. It creates a connection-local
table of 100 experiments × 1,000 operations, then counts known completions
in one 100-tick interval. The same MySQL session executes 2 warmups and 20
measured calls per layout including client overhead.

| MySQL 8.4.13 on local socket | EXPLAIN access | median ms |
|---|---|---:|
| No index | ALL | 26.4297 |
| (experiment, finish_ns, known) | range | 0.1446 |

The equality prefix narrows the search to one experiment. Ordered finish
times bound the scan, and the index contains the known flag. The synthetic
table isolates that index. Actual operations have a primary key, larger
payloads and foreign keys. Expect extra storage and insertion cost. These
warm results don't measure production throughput or cold reads.
