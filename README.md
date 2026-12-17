# ARENA

[![CI](https://github.com/arjun63phoenix/ARENA/actions/workflows/chaos.yml/badge.svg)](https://github.com/arjun63phoenix/ARENA/actions/workflows/chaos.yml)

A small Linux Raft key-value store and a reproducible chaos lab. Three
independent Go processes use real files and HTTP. The controller kills
children, changes peer RPC delivery, drives concurrent clients and checks
the resulting history. The optional services turn a finished experiment
into a MySQL dataset, charts, live alerts and recovery actions.

**Start with `make test`.** It needs no secrets, database, broker or hardware.
[Wire contract](docs/contract.md) · [Test record](results/README.md) ·
[MySQL benchmark](db/README.md) · [Physical setup](console/README.md)

## Status

| Part | State |
|---|---|
| Local three-node lab on Linux | Tested before the latest code changes |
| GitHub Actions | Passing |
| Telegram bot | **Unverified**: no real messages sent |
| VM deployment | **Unverified**: never run on a VM |
| ESP32 hardware | **Unverified**: an earlier firmware compiled; never flashed |

## Failover demo

![Replay of a recorded failover run](docs/failover.gif)

Replay of a [recorded run](results/raftkv-failover.json), slowed from 6 s to 10 s.

![Measured failover latency, election and fitted risk](results/4490b8d6866faf0be9b0ed66.png)

## Architecture

```mermaid
flowchart LR
  Y[YAML scenario] --> C[Go controller]
  C -->|process control and peer filters| R[Three Raft nodes]
  C --> W[Three concurrent clients]
  W -->|read, write, CAS| R
  R -->|status| C
  R --> D[Per-node WAL and snapshots]
  W --> H[Timed operation history]
  H --> K[Linearizability search]
  K --> C
  C -->|GET /result| I[Python importer]
  I --> M[(MySQL)]
  M --> P[Pandas and scikit-learn]
  P --> S[Streamlit and PNG reports]
  P -->|model coefficients| A[Recovery agent]
  A <-->|status, risk, heal, shed, alert| C
  C <-->|HTTPS proxy| E[ESP32]
  C <--> T[Telegram bot]
  C -->|arena/events| Q[Local MQTT]
```

### Build and test

Use Linux, Go 1.23+ (tested with 1.26.12), Python 3.11+ (tested with
3.12), GNU Make and OpenSSL. Work from the extracted ARENA directory.
The first build downloads the YAML module. The build commands disable
Git metadata stamping so source archives work outside a checkout. Linux file locks and child
death signals require Linux, including for development under WSL2.
The interactive lab uses loopback ports 7100–7102 and 7300. Tests pick free
ports from 20000–29999.

```sh
make test
# Optional race detector, requires a C compiler
go test -race ./...
```

The suite builds normal and intentionally broken executables, runs vet
and Go tests, kills a real leader, exercises recovery and checks three
histories. The broken binary deliberately answers reads with an impossible
value. Only that negative control must fail the checker. CI repeats this
on every push and pull request. Histories go under results/latest/.
The checked-in examples remain intact.

### Run a three-node lab

```sh
make build
umask 077
# Create once in a fresh extraction. Keep .env private.
cp .env.example .env
sed -i "s/^ARENA_TOKEN=.*/ARENA_TOKEN=$(openssl rand -hex 32)/" .env
sed -i "s/^LAB_TOKEN=.*/LAB_TOKEN=$(openssl rand -hex 32)/" .env
set -a
. ./.env
set +a
./bin/controller
```

In another shell, from the same directory, load the local environment and
start a run after a leader appears. Use only your own trusted .env file.
The helper below keeps the token out of the curl argument list.

```sh
set -a
. ./.env
set +a
lab() {
  printf 'Authorization: Bearer %s\n' "$LAB_TOKEN" |
    curl -fsS -H @- -H 'Content-Type: application/json' "$@"
}
base=http://127.0.0.1:7300
lab "$base/status"
lab "$base/run" -d '{"scenario":"failover"}'
while lab "$base/status" | grep -q '"running":true'; do sleep 1; done
lab "$base/result" > /tmp/arena-run.json
./bin/check < /tmp/arena-run.json > /tmp/arena-checked.json
python3 -c 'import json; print(json.load(open("/tmp/arena-checked.json"))["verdict"])'
```

The CLI exits 0 for PASS and nonzero otherwise. Inspect `offending` and
`error` in the output. Replay the negative example with
`./bin/check < results/buggy-failover.json > /tmp/witness.json` and expect
exit 1. Use Ctrl-C to stop the supervisor. Its Linux children die with it.
Storage remains under data/0 through data/2. Pass `-dir` with a fresh path
for a new cluster. Never reuse a member directory with a different peer
order, membership, or cluster. Keep the data directory on a local filesystem
that honors fsync and atomic rename.

| Scenario | Schedule |
|---|---|
| failover | Kill leader, restart, isolate node 2, reconnect in 6 s |
| quorum | Delay peers, pause two, recover, drop 60% on one peer in 8.5 s |
| demo | Kill at 10 s, restart at 17 s, split 2+1 at 20 s, heal at 40 s |

Edit controller/scenarios/*.yaml. Use sorted offsets within a 1–60 s
duration. Each filter replaces the target's prior filter. Partition sets
both directions on reachable nodes. Issue heal before changing fault
types for a clean baseline. A final heal runs after the workload.
Leave the agent off when measuring unassisted recovery.

### Storage and analytics

Install MySQL 8.4 locally with an administrative account. From the project
root, run `mysql -u root -p < db/schema.sql`. In an administrative MySQL
session, create a dedicated importer. Save its generated password privately.

```sql
CREATE USER 'arena_app'@'localhost' IDENTIFIED BY RANDOM PASSWORD;
GRANT SELECT, INSERT ON arena.* TO 'arena_app'@'localhost';
```

Put MYSQL_PASSWORD in .env, quoting it safely for your shell. Use
MYSQL_SOCKET for a private Unix socket or MYSQL_HOST for a local TCP
connection. Reload the environment in each service shell. A separate
dashboard account needs only SELECT. Only the benchmark requires CREATE
TEMPORARY TABLES. Use separate service environments outside this local demo.
Do not share the database administrator account.

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -r requirements.txt
set -a
. ./.env
set +a
# Reproduce reports with both target classes
python -m analytics.report results/raftkv-failover.json results/raftkv-quorum.json
# Or collect the last finished experiment once
python -m analytics.report
# Or leave this running alongside the controller
python -m analytics.report --watch
```

In another activated shell with MySQL access run
`python -m streamlit run analytics/dashboard.py --server.address 127.0.0.1`.
Open [the dashboard](http://127.0.0.1:8501) and rerun to refresh the
selector. Each import writes the original JSON and normalized rows in one
transaction. Re-importing an ID skips insertion. The controller retains
only the latest finished run in memory. Allow the watcher to collect it
before starting another or shutting down. Save /result separately for
guaranteed replay. Charts and metrics appear as results/ID.png and
results/ID.json. The latest 50 database runs feed the dashboard.

### Healing, events and consoles

Start `python -m agent.heal` in a separate activated shell with LAB_TOKEN.
The agent reads results/model.json, polls the lab about every 100 ms and
posts its score. A bundled example model is included. The importer replaces
it after fitting on runs containing both classes. Without a model,
the agent can use an externally posted score. It restarts a missing child
after three misses with a five-second cooldown. Paused nodes remain paused.
Loss of a reachable majority or risk ≥ 0.70 slows each worker to a 200 ms
think time. Ten healthy polls with risk below 0.40 restore the usual 35 ms.
Read /status for the last alert. The actions are deterministic. No external
LLM or summary service is required.

For live MQTT events, install Mosquitto and its command-line clients.
Use a loopback-only broker on 1883, set MQTT=1 before starting the
controller and run `mosquitto_sub -h 127.0.0.1 -t arena/events`. Expect
start, election, fault and finish events. Enable the agent to see alerts.
The lab assumes a trusted local broker. Never expose this listener.

See [ESP32 wiring, secure provisioning and Telegram checks](console/README.md).
The controller binds to loopback. Keep Raft ports and the controller off
the public internet. The board needs a restricted HTTPS reverse proxy.
Treat ARENA_TOKEN as peer administrator access and LAB_TOKEN as operator
access. The optional DEVICE_TOKEN (ESP32) can only read /status and start runs. Every holder of a given token has its full privileges.

## Observed results

These measurements are from the archived unassisted runs on one cloud
Linux host. The [test record](results/README.md) distinguishes later runs.

| Build and scenario | Calls | Verdict | p50 / p95 / p99 ms | Leader replacement |
|---|---:|---|---|---|
| Normal failover | 313 | PASS | 10.25 / 52.46 / 146.44 | 524 ms |
| Normal quorum | 295 | PASS | 12.53 / 54.44 / 230.32 | No kill |
| Broken failover | 311 | FAIL as expected | See witness | 3 witness calls |

The failover run completed 54.95 operations/s before the kill and 41.90/s
from kill to scheduled heal. The quorum run recorded zero completions
while two members were paused. Shaded intervals on the latency chart
mark fault windows. Election time measures kill dispatch to the first
sample with a different leader, with roughly 100 ms sampling granularity.
Latency includes discovery and retries. Throughput counts completed known
responses by completion time, including failed CAS comparisons.

## Correctness boundaries

- Static membership and honest peers. Randomized election timers, persistent
  term and vote, log matching, current-term majority commit and a leader
  barrier implement Raft. Reads also enter the log. A fresh read needs a
  majority. Repeating an ID returns its original receipt, including the
  old value of a read. Use a fresh ID for each new logical call.
- The CRC-framed WAL syncs the current log suffix and hard state before
  acknowledgement. A new generation replaces the old file after 64
  committed entries or 256 records. Snapshots retain KV state and all
  receipts, enabling replay-safe retries. A partial final frame is discarded
  on restart. A checksum mismatch stops the node. Receipt growth is
  unbounded. Request bodies for snapshot transfer have a 32 MiB cap and
  WAL frames a 128 MiB cap. Use short experiments and fresh clusters.
- Three workers share one fresh register per experiment. The checker
  partitions by key, respects real-time precedence and searches valid
  read/write/CAS transitions from the empty string. It memoizes failed
  states. Retries form one interval. Timed-out operations can complete
  later or be omitted. Empty evidence, over 5,000 calls per key or search
  exhaustion after 100,000 visits can yield INCONCLUSIVE. PASS means the
  recorded history admits a legal ordering. It cannot prove every schedule,
  availability or resilience to permanent disk loss.
- Isolation Forest flags unusual samples. Logistic regression uses latency,
  observed commit lag and first differences to estimate fewer than two
  reachable, unpaused members five polls ahead. This proxy misses network
  splits between reachable nodes. The example fit uses only 132 labeled
  windows, with no holdout or calibration. Its score did not anticipate
  the tested quorum outage. Treat risk and anomaly marks as exploratory.
- The lab uses real processes on one host. Fault hooks approximate network
  failures at the RPC boundary. HTTP reachability and an advertised leader
  do not establish a working quorum. In-flight RPCs may outlive a fault.
  A single-node VM provides persistence without fault tolerance.

See [one-node Linux VM setup](deploy/README.md) for deployment and manual
verification. GitHub Actions, hardware and external-service checks remain
listed separately in [the test record](results/README.md).
