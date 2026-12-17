# ARENA v1 — wire contract

UTF-8 JSON over HTTP. All requests require Authorization: Bearer followed by
a space and the relevant random token (at least 32 characters). Use loopback
or authenticated TLS tunnels. GET has no body. POST takes one object.
Responses are 200 JSON unless stated. Errors use {"error":string} (400 invalid,
401 unauthorized, 409 conflict, 503 unavailable/unknown outcome). Standard HTTP
routing errors may be plain text. Times ending in _ms are milliseconds.
IDs and counters are nonnegative integers except request and experiment IDs
(strings). Nodes use zero-based positions in a fixed ordered peer list.
Field syntax below is name:type. Brackets indicate arrays. Empty arrays can
encode as null. Timestamps in histories are nanoseconds relative to experiment
start from a single monotonic clock.

## Core (ARENA_TOKEN, trusted peers and supervisor only)
- GET /status → {id:int,role:follower|candidate|leader,term:int,commit:int,
  lag:int,paused:bool}. Lag is known leader commit minus local commit,
  floored at zero. A disconnected follower's estimate can be stale.
- POST /kv takes Command {id:string,key:string,op:read|write|cas,value:string,
  expect:string}. Omitted strings default to empty. Key and ID are 1–96
  ASCII letters, digits, underscore or hyphen. Values up to 256 bytes.
  Absent key reads as empty. Write replaces, CAS replaces iff equal to expect.
  Returns Result {ok:bool,value:string} with value after the operation.
  Failed CAS returns false with current value. Retry an ambiguous request with
  identical fields and ID. ID reuse with different content returns 409.
- POST /chaos replaces inbound peer RPC filter with {blocked:[int],drop:int,
  delay_ms:int,paused:bool}. Drop is percent 0–100, delay 0–5000.
  Pause also stops consensus ticks, outbound participation and KV service.
  {} clears the filter. Returns {}. In-flight messages may still arrive.
- POST /vote {from:int,term:int,index:int,last_term:int} → Reply
  {term:int,ok:bool}. Index and last_term describe candidate log tip.
- POST /append {from:int,term:int,index:int,last_term:int,commit:int,
  entries:[Entry],snapshot:Snapshot|null} → Reply. Index and last_term
  identify predecessor or included snapshot boundary. Entry is
  {term:int,command:Command} with empty command for leader barrier.
  Snapshot is {index:int,term:int,kv:{string:string},
  seen:{string:{command:Command,result:Result}}}. Success acknowledges
  through index + count(entries). Peer messages assume non-Byzantine members.

## Controller (LAB_TOKEN for consoles, operator, analytics and agent)

The optional DEVICE_TOKEN (ESP32) is accepted only for GET /status and POST /run.
- GET /status → {nodes:[Node],leader:int,term:int,latency_ms:number,
  risk:number,running:bool,scenario:string,id:string,verdict:string,
  shed:bool,alert:string}. Node extends core status with up:bool.
  Leader is highest-term reachable unpaused leader or -1. Latency is
  last completed client interval. Risk is 0–1 or -1 when unavailable.
- POST /run {scenario:string} selects a local YAML basename, returns
  {id:string} immediately. Only one experiment at a time. 409 if busy.
  YAML has duration_ms:int and faults:[{at_ms:int,action:kill_leader|
  partition|heal|pause|delay|drop,node:int,amount:int}]. Partition isolates
  node from all others. Node defaults to zero. Amount is delay or drop.
  Heal restarts stopped members and clears filters. Automatic final heal.
- POST /heal {node:int} restarts a stopped lab child, clears its filter.
  POST /shed {enabled:bool} slows offered workload.
  POST /risk {risk:number} supplies predicted probability.
  POST /alert {message:string} sets last alert (1–240 bytes).
  All four return {}.
- GET /result → most recent finished Experiment or 409. Experiment is
  {id:string,scenario:string,started:string,duration_ms:int,faults:[Fault],
  operations:[Operation],samples:[Sample],verdict:PASS|FAIL|INCONCLUSIVE|ERROR,
  offending:[Operation],error:string}. Started is RFC3339 UTC.
  Fault {at_ms:int,action:string,node:int,amount:int} records actual dispatch.
  Sample {at_ms:int,nodes:[Node],leader:int,term:int,latency_ms:number}.
  Operation {start:int,finish:int,command:Command,result:Result,known:bool}.
  Unknown means completion may occur after the observed timeout or never.
  Each experiment has fresh keys. Checker CLI reads Experiment JSON on stdin
  and emits the checked Experiment. Analytics imports this same document.
- Optional MQTT topic arena/events, QoS 0, non-retained. Controller publishes
  {id:string,kind:start|fault|finish|alert|election,message:string} as JSON.
  Delivery is best effort. HTTP remains authoritative.
- Dashboard reads the persisted report data. SQL, MQTT, Telegram Bot API
  and local supervisor process control use their native protocols. Telegram
  commands in the authorized private chat are /status and /run NAME.
