# Verification record

The measurements come from local processes in a Linux x86-64 cloud workspace.
The Go toolchain was 1.26.12. Python was 3.12.14. The analytics run used
mysql-connector-python 9.7.0, pandas 2.3.3, scikit-learn 1.10.0,
matplotlib 3.11.2 and Streamlit 1.68.0.

| Check | Outcome | Evidence |
|---|---|---|
| Phase 1 three-node process kill | New leader, 70/70 acknowledged writes, snapshot catch-up, cold restart and CAS retry passed | [failover.txt](failover.txt) |
| Phase 2 negative control | FAIL as required, 3-call witness | [History](buggy-failover.json) |
| Phase 2 normal | PASS for failover and quorum | [Log](chaos.txt), [failover](raftkv-failover.json), [quorum](raftkv-quorum.json) |
| Phase 3 MySQL 8.4.13 | Schema, 2 experiments, 608 operations, 11 faults and 426 member samples | [Counts](mysql.txt), [benchmark](index.txt) |
| Report and analytics | Generated and inspected failover chart. Both experiments loaded in Streamlit AppTest | [Pipeline](pipeline.txt), [failover](4490b8d6866faf0be9b0ed66.png), [quorum](653254e890b0ff754972bda1.png) |
| Phase 4 ESP32 | PlatformIO compiled and linked with temporary settings | [Build](firmware.txt) |
| Bot logic | Unauthorized chat ignored and authorized /run dispatched with mocked controller | Local Python check only |
| Phase 5 agent | Killed node returned before scheduled heal. Majority loss reduced load and stable recovery restored it. Both checked histories passed | [Healing](healing.txt) |
| Local MQTT | Mosquitto 2.0.21 subscriber received controller events | [Events](mqtt.txt) |
| Single-node binary | Cold read after restart, 400 malformed body, 401 auth and 409 conflicting ID passed | [Smoke test](single.txt) |
| Repeat build and suite | go build ./..., go vet, go test, go test -race, process tests passed. Repeat counts were 276 broken, 286 failover and 296 quorum | [Suite](suite.txt) |
| 45-second demo | PASS for 2,542 operations with leader kill and 20-second partition | [Demo log](demo.txt) |
| Live import | Separate run via /run and watcher stored all 263 operations and rendered a PNG | [Import](live-import.txt) |

A separate live agent run used race-instrumented controller and node
executables. No race was reported in that run. The archived Go unit tests exercise
the checker. Core, controller and auth tests were added later. The Python integration tests exercise the Go processes.
The archived reports and model use the original two normal runs.
Experiment IDs, counts, leaders, timing and anomaly counts vary on replay.
The agent's maximum observed score in the quorum run was about 0.21,
below the 0.70 trigger. Direct loss of a majority caused the intervention.

## Unverified and manual checks

- No ESP32 board, physical LEDs, OLED, buzzer, Wi-Fi or TLS proxy were
  exercised. No Telegram credentials were used or real messages sent.
  Follow [the console guide](../console/README.md) for both.
- No VM was created. The installation script passed shell syntax checking.
  Full systemd verification was unavailable because the host denied access
  to /run/systemd. Follow [the VM checks](../deploy/README.md).
- No hosted GitHub Actions run. In your repository enable Actions, push
  a commit, inspect the chaos job and download its histories. In a test
  branch, build the normal executable with the buggy tag as well and
  confirm the job goes red. Revert that test change.
- No multi-host partitions, power-loss hardware tests, long-duration soak
  tests or out-of-sample prediction evaluation. CI uses the two short scenarios.
