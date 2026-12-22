# Enterprise readiness: evidence and open gates

Review date: 13 November 2026. **Not enterprise-ready or ready for owner update.**
The owner wants the complete server-to-edge product, not an isolated recovery
fixture. The handoff must include server update steps and a fresh edge EXE
available from the dashboard, with matching version, checksum and installation
instructions. Existing installation, identity and saved configuration stay intact.

This is a code/evidence review, not approval to change an owner deployment, add
infrastructure, spend money, publish a release or merge main. Work stays on free
local/disposable test resources. Do not assume multiple nodes or a new broker,
cache service or queue just because the requirement says "enterprise".

## Architecture already present

The existing modular Go API, ingest process, PostgreSQL, MQTT broker and edge
SQLite queue remain the starting point. Cache and background-work changes must
fit their actual consistency, authorization and failure boundaries.

| Area | Grounded implementation | Evidence and remaining gate |
|---|---|---|
| Read caching | `cmd/api/cache.go` gives live reads 2s TTL, configuration lists 10-30s, tenant invalidation after successful mutations. Customer-scoped users bypass shared tenant entries. `internal/respcache` bounds entries/body size, coalesces concurrent misses and refuses personalized/cache-control responses. | Local/shared unit and race tests; real-Postgres API tenant/invalidation test. A bounded JWT+HTTP+PG baseline now mixes300 reads,20 profile writes and20 immediate read-after-write checks across2tenants/4readers; cache hits and invalidation observed. Small synthetic fixture only; mixed MQTT ingest/report load and outage/soak still unproved. |
| Optional shared cache | `internal/redisx` supports verified TLS, optional client certs, ACL credentials and DB selection. Shared read errors bypass caching, not stale local fallback. Generation invalidation spans replicas when the store succeeds. | Fake transport/failure tests remain distinct from the real `TEST_VALKEY_BINARY` test, now executed against hash-checked official Valkey9.0.7 with race detector. Two in-process caches share one actual mTLS/ACL endpoint; no real multi-host/failover evidence. Failed invalidation permits TTL-bounded stale entries; no stronger guarantee. No distributed miss lock. |
| Cache handler failure | A handler panic formerly retained its single-flight entry indefinitely. Local correction releases only the failed flight, keeps partial output uncached and preserves the panic for HTTP handling. | Red regression reproduced for both modes, then cache race suite10repeats and real loopback HTTP recovery test pass. Cache race10repeats, real loopback HTTP panic/retry, and full fresh-Postgres Go suite pass. Local tested; separate exact5ee8d8d CI passes all4jobs, not a deployed fix. |
| Login state | `cmd/api/sessions.go` stores tracked JWT session IDs/revocation in PostgreSQL. Configured OAuth one-use state is a separate store; readiness depends on it when shared state is selected. | Do not describe all sessions as Redis-backed or use cache outage policy for authentication. Tenant/role/customer scope and revocation must remain checked before cached handlers. |
| Telemetry ingest | `cmd/ingest/main.go` validates topic-bound identity, inserts deduplicated telemetry, then invokes position/rules/flows synchronously. Duplicate inserts skip derived work. Reconnect reinstalls all subscriptions and refuses silent partial subscription. | Fresh local baseline on this review: compiled edge pairing/ACL watcher, certificate-required MQTT/compiled-ingest reconnect and source-apply/live-reload/110-reading tests all pass on fresh PG. These are synthetic source tests, not hardware or load evidence. Need sustained ingest with dashboard/report reads, DB interruption, restart/reconnect and post-insert derived-work failure tests. No durable derived-work/outbox guarantee follows from QoS1. |
| Background work | API starts leader-elected report, flow, KPI, retention/index jobs using PostgreSQL advisory-lock ownership. Report concurrency has refusal limits rather than an unbounded queue. | Lock tests and component tests do not prove all jobs together under load. Need ownership loss, shutdown, bounded backlog, duplicate effect and restart evidence. Preserve explicit notification/control approval gates. |
| DB performance | Per-replica pool is configurable; telemetry has partitions/retention/rollups. Report load notes include a 2.4M synthetic row test and significant dead-row/vacuum sensitivity. | No customer capacity figure inferred. Capture query plans, pool waits, row growth, p95 and memory on a defined local fixture; test tenant fairness and overload refusal. |
| Observability | Health/readiness, logs and load harness exist. Admin snapshot/Prometheus/support and minute history now expose cache hit/miss/invalidation/failure counters and API client-pool utilization/acquisition stats. | Real-PG integration and race tests cover exports, disabled cache, history and admin boundary. No cluster aggregation, automatic alert thresholds or operator backlog monitoring is inferred; built-in charts do not yet graph these new signals. |
| Installation/update | Production provider now owns staging/proofs/cleanup with exact journal/image/manifest guards. Native Windows and Linux fixture evidence is recorded in `edge-secure-migration.md`. | v63 exact8f0354c scoped native fixture passes all3jobs/Linux44m26s, including lost-both-cleanup recovery; v62 interpreter crash remains unaccepted/unexplained. Later cache commits are not covered by that native run. Production entry/reviewer/menu integration is incomplete. |
| Backup/restore | Migration recovery protects the exact reviewed DB/runtime transaction and retained rows. Existing backup/restore tools are separately documented. | Actual backup/restore scripts now roundtrip a full93-table synthetic schema into a second fresh local PG DB via Docker transport shim; all row fingerprints/migration reapply/tenant latest-read boundary pass under race detector. Still not clean-host/container/edge key/files/secrets/Windows/real-certificate recovery or a measured RPO/RTO. |
| Dashboard fresh edge package | `EdgeDownloads.tsx`, `cmd/api/edge_packages.go`, package build manifest and native installer tests implement same-server authenticated inventory/download plus SHA256 verification. | Real 0.2.2 artifacts now run through the handler in CI: TLS, JWT, byte-identical downloads, per-architecture PE/ELF, and the Windows exe's embedded guided payload read back, with a 0.2.1 exe rejected. Still needed: an actual browser download and a fresh Windows install/pair/source/test/save/apply/recent-reading handoff. |
| Hardware/deployment | Protocol drivers and source setup exist, with model-specific profile gates. | Physical COM port/slave/submodel/word decoder and actual meter readings remain unverified. Deployment TLS/ACL, target load/soak and external review gaps remain explicit. |

## Next acceptance sequence

1. Finish exact v63 native diagnostics and retain all failures. Do not skip fresh
   guards or treat a changed timer as a proven crash correction.
2. Finish production reviewed entry/menu and combined dashboard package flow.
   Prove no owner system is modified during preparation and no defaults silently
   create discovery, anonymous network access or managed commands.
3. Run a bounded local mixed-workload baseline with defined tenant/device/rate,
   read/report clients, duration and resource limits. Capture freshness, query
   latency, errors/refusals, pool use, CPU/memory, queue/backlog and duplicates.
4. Inject cache outage, handler failure, DB unavailability, broker disconnect and
   one process restart, separately and in the mixed flow. Require recovery and
   tenant isolation, identify any durability gap before selecting a queue change.
5. Verify backup/restore and final server update plus dashboard EXE together.
   Report remaining owner/hardware/deployment checks without calling the product
   enterprise-ready. Any live deployment, external effect or paid resource still
   needs its existing authority.

## Source pointers and limits

Read code and exact tests, not an old "implemented" label, when changing a gate:

- `server/cmd/api/cache.go`, `server/internal/respcache/*`
- `server/internal/redisx/{config,redisx,preflight,valkey_test}.go`
- `server/cmd/api/{main,sessions,cache_test,cache_mixed_test,edge_packages,edge_packages_test}.go`
- `server/cmd/ingest/main.go`, `server/internal/leader`, `edge/internal/queue`
- `web/src/components/{EdgeDownloads,EdgeDownloads.test}.tsx`
- `docs/{edge-secure-migration,backup-restore,report-load-test,slo,deployment}.md`

This review corrects stale architecture prose about Redis sessions, TLS and
outage behavior. Other historical readiness docs may still carry earlier scope
and must not be read as current approval or acceptance.

## Local baseline records (13 November 2026)

- Cache race suite10repeats passes, including actual loopback HTTP recovery after
  injected cached-handler panic in both local/shared modes. Shared transport in
  this contract is a deterministic fake, not a real Redis deployment.
- `TestIntegrationMixedCacheReadsAndProfileWrites` with race detector:2tenants,
  4readers,300reads across profiles/latest/series,20profile writes,20postwrite
  cache-freshness checks.340completed requests, zero test failures. Example run
  elapsed192ms,p50 1.84ms,p95 7.70ms; tiny seeded local data, not a capacity number
  or SLO pass for a real deployment. JWT signature/tenant boundary is exercised;
  full live-role/session-revocation middleware is outside this harness.
- Real compiled edge/ingest with disposable Mosquitto2.0.11 and fresh local
  PostgreSQL: pairing proof+ACL watcher, mTLS MQTT reconnect/identity/dedupe and
  source apply+live polling reload all3pass. Synthetic Modbus TCP110reading,
  no physical meter/Windows SCM/production endpoint claim. Separate tests, not
  one combined load/fault experiment.
- Full fresh-Postgres Go suite passed after the cache panic fix. New mixed-flow
  test is individually race-checked and a final full fresh-Postgres suite refresh
  including it also passes; separate remote Go/web/security/Compose CI now passes exact5ee8d8d. Native v63 is a different exact snapshot and passes scoped lifecycle acceptance, not these later cache changes.

- Official Valkey9.0.7 Jammy x86_64 binary, SHA256
  `bf0f19982dd464ea111617608a90f1a6eaad2c9c59b2e289cbc1591129f6d2e4`:
  `TestValkeyTransport` under race detector passes3repeats. Actual verified TLS,
  client certificate enforcement, hostname/CA/password/ACL refusal, selected DB
  isolation, command preflight, one-use GETDEL and TTL are exercised. Two
  in-process cache instances share that endpoint;5generations each launch12reads
  after completed invalidation and assert fresh values. An injected handler panic
  leaves no poisoned flight or partial shared entry; a retry and other-instance
  hit succeed. Killing the endpoint bypasses caching rather than returning stale
  local data. No overlapping-write linearizability, external deployment, multi-host
  failover or capacity claim. Noble binary requires a newer glibc than this host;
  the compatible official Jammy binary was used, with no OS changes.
  Vendor sources: https://valkey.io/download/ and
  https://download.valkey.io/releases/valkey-9.0.7-jammy-x86_64.tar.gz with
  https://download.valkey.io/releases/valkey-9.0.7-jammy-x86_64.tar.gz.sha256.

- `TestIntegrationMQTTTLSPipeline` now includes a single combined bounded flow:
  actual mTLS Mosquitto/generated ACL -> freshly compiled ingest -> fresh PG ->
  cached HTTP latest and uncached series with JWT tenant separation.80synthetic
  events plus8duplicate publications run alongside4readers x150requests; one
  extra ingest TCP reconnect occurs while reads continue. Publishing pauses for
  subscription recovery, so no disconnected clean-session losslessness is implied.
  All80unique events remain once and the final5079reading becomes visible through
  the2s cache TTL. Example race run:4.02s mixed section,612HTTP requests including
  freshness polling,maxHTTP11.46ms,310cache hits,client pool2/20 and2empty
  acquisitions. These are local synthetic observations, not capacity/SLO numbers.
  No report execution, full auth/session middleware, all background jobs, DB fault,
  broker process restart, hardware or production deployment is covered. Initial
  harness run incorrectly timestamped the new batch before its own previous
  future-stamped barrier; rows were stored but the older latest value correctly
  won. New batch is now explicitly after the retained max timestamp; fresh rerun
  passes. This was a fixture correction, not a product fix.

### Separate remote cache snapshot result

Run43386173504 on d0aaafc is **not accepted**: web/security/Compose pass but
Go stops in `TestActualPostgresConnectedDeniedClosedAndNoMutation`. The fixture
passed CI's DNS name `localhost` to a production proof that deliberately accepts
only explicit numeric IPv4 endpoints. Later transport/edge steps did not run.
The correction is test-only: map the fixture's localhost to explicit127.0.0.1,
compare actual server/client addresses from an independent direct SQL connection
instead of assuming Docker NAT is127.0.0.1, and exercise local-socket proof only
when that socket actually exists on the runner. TCP proof stays mandatory;
production endpoint/admission guards are unchanged. A local service socket is
not inferred from a path reported by a remote service container.
Source: https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43386173504

Run43390305755 on307cd1b is also **not accepted**: web/security/Compose pass,
Go's new cache/pool history test canceled its sampler at100ms and found2of4
signals on the CI runner. Full117999-character raw inspected. Endpoint proof
now passes; later MQTT/Valkey/edge steps did not run. The test now waits for all
four real persisted signals with a15s bound, then cancels/joins the sampler.
No production sampler behavior, guard or assertion scope was weakened.
Source: https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43390305755

### Separate cache/enterprise CI acceptance (13 November,14:33IST)

Exact `5ee8d8df716881c11393034e7e2f30042093f5a4`, run43394130687 passes
all4 Go/web/security/Compose jobs. Full Go raw74261characters/736lines inspected.
The endpoint transport proof and real metric-history test pass in the full server
suite. Plaintext compiled-ingest MQTT and generated-ACL mTLS tests actually run;
the latter includes80events+8duplicate sends during600JWTlatest/series reads and
one extra TCP reconnect with publication paused. All80unique rows and final5079
freshness pass. Example runner mixed section4.03s/615HTTP responses/max11.72ms/
313cache hits is a bounded synthetic observation, not target capacity or an SLO.
Official hash-checked Valkey9.0.7 mTLS/ACL race test actually executes and passes
5generations x12readers, failed-flight recovery, expiry and endpoint outage bypass.
Edge tests/builds and linux-arm64/windows-amd64/windows-arm64 crossbuilds complete.

The full93-table backup/restore roundtrip remains a separate explicit local
opt-in test, not a claim that this CI ran it. Native8f0354c acceptance is also a
separate snapshot; no new native installer/Windows service evidence follows from
this Go/web/Compose run. Previous d0aaafc and307cd1b failures above remain recorded.
No owner deployment, main merge, release or full enterprise-readiness claim.
Source: https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43394130687
Go raw: https://github.com/abhisekrath00-ux/iot-platform/commit/5ee8d8df716881c11393034e7e2f30042093f5a4/checks/131780842169/logs

## Prepared update review product entry (local, not activation)

`setup.sh secure-update-review PROJECT RECEIPT` and the separate "Review prepared
server update" menu entry read the exact private application-only preflight
receipt and both immutable runtime snapshots. They show only project, plan hash,
writer names and immutable image IDs. Resolved environment, connection strings,
DB user, bind paths and credential/session/certificate bytes are not output.
The review runs no Docker command, callback, schema operator or service change;
no journal/selection file or Python bytecode is created. It does not create a
plan, approve downtime or authorize an update. Missing/changed inputs return
failure, not a legacy upgrade fallback. Live runtime and same-server dashboard
EXE are explicitly NOT verified. The menu Upgrade hint now says legacy only / secure upgrade unavailable; the
action refuses secure state before any write and explains that plan review is
read-only, not approval. Production Upgrade execution remains separate.

The production adapter constructor and this review now share a pure file-plan
check. In addition to exact scope/installation/project/database/writer/image-only
change rules, both runtime paths must be present with matching hashes in the
manifest and the recorded current-image set must match the old plan. Hashing an
unrelated valid file cannot substitute for binding the runtime snapshots.

Local evidence:5review groups,8adapter,10Coordinator,10recovery,11provider and
10production-lifecycle contract groups pass; all31 non-native secure test files
pass. Current review5/adapter8 also pass Python3.14. Full Go tests pass on another
fresh PostgreSQL database.
Contracts also bind the exact previous/recovery read-only dependencies in both
manifests; omitted/extra recovery inputs and changed binds fail closed. Contracts cover secret-safe errors, missing/changed manifest/runtime/current
images/database/writers and no-Docker/no-file-write CLI/menu behavior. Actual
PTY menu output and synthetic plan CLI output were rendered and pixel-inspected.
These are local contracts, not a new native Docker or owner-host acceptance.

The next production activation gate is concrete: a fresh target/action/downtime
reviewer and mandatory live runtime/source/ingest/background acceptance plus
previous-image compatibility, not no-op callbacks. Retained gateway/profile/
device list equality alone excludes saved device connection config and many
scheduled behaviors. The gateway YAML download also writes an audit event and
contains generated source/rule config, so it is not silently added as a generic
read-only acceptance endpoint. The background set includes report/flow schedules,
automatic commands, KPI/geofence/escalation/forecast, retention/index, metrics and
calendar/on-call. Safe bounded acceptance needs defined semantics without
triggering real actuator or notification effects. Final matching server build,
dashboard EXE download/install and preserved identity/config evidence stay open.

## Leader lock-session loss (local follow-up, not c743 native scope)

A real local PostgreSQL fixture terminated only the dedicated advisory-lock
backend while the process/cooperative callback stayed alive. A second session
acquired the same lock immediately; the old job context remained live until the
5s watchdog (initial proof4996ms, takeover0ms). No notification, report delivery
or actuator effect was generated. This is a demonstrated overlap opportunity,
not proof of duplicate business effects. Graceful cancel and process SIGKILL
coverage did not exercise this failure mode. Session locks and cooperative
cancellation do not fence downstream effects or promise exactly-once execution.

The narrow local correction gives each watchdog check a2s context deadline,
cancels/joins the watchdog before unlock or pool reuse, bounds unlock/close and
closes the connection if unlock cannot be confirmed. It does not shorten the5s
check interval, replace the leader design, add infrastructure or eliminate the
connection-loss overlap window. Job/effect-specific fencing or idempotency is
still needed wherever overlapping effects are unsafe.

New bounded-watchdog timeout/cancel/join contracts and actual backend-loss/
cooperative-job-join/pool-recovery regression pass with the race detector over
3repeats alongside graceful and two-process SIGKILL tests. The regression logs
old-context state at successful takeover rather than asserting a scheduling-
dependent overlap duration. This local slice is not part of the pending c743
native acceptance; no owner deployment or combined update readiness follows.

## c743 native failure retained (13 November,16:45 review)

Exact c7432baf38bc1972dc7d5053f036d8110eafba24 general CI43407489890
passes all4jobs, but native43407540332 is NOT accepted. Linux failed at27m43s
in actual production-provider activation, before the planned lost-release
injection. Repeated exclusive-admission verification found the DB was not
exactly closed/zero-session behind local-only HBA. Transition remained blocked;
rollback refused the incomplete provider stage and no database restore ran.
Both Windows native jobs pass their scoped contracts/service lifecycle. This
is not the older v62 interpreter crash and no correction is inferred from it.

Full Linux raw log759452characters/5953lines retained. It proves prior forced
candidate rollback and lost-cleanup fresh recovery reached their assertions,
not the later activation/release success. The combined exclusive error did not
record which predicate changed; root cause remains unverified. A diagnostic-only
follow-up preserves every fresh guard and reports fixed failed-check codes for
closing stage, empty peers, closed database, zero sessions and local-only HBA.
It emits no raw catalog, session rows, HBA bytes, names or credentials. Injected
facet tests fail closed and assert redaction under Python3/default and3.14.
This is better failure evidence, not a timer change, retry or claimed fix.

## Local command publication claim, 13 November 2026, 17:08 IST

Unpublished follow-up to60f97e7. This does not change that tip's native validation
or resolve the c743 exclusive-guard failure. The earlier local reproduction
passed an already-sent command to dispatchCore and observed a new mock publish.
The old path read without an approved/unexpired predicate and published before
its conditional state update. Stale concurrent sweeper selections could both
reach publication even with cooperative leader cancellation.

The local patch atomically claims an approved, unexpired, tenant-scoped row as
outcome_unknown before publishing. A refused or unconfirmed claim never permits
publication. No automatic retry resets that claim after a process exit, publish
error or lost acknowledgement. The sent state means broker acceptance was
recorded, not edge execution or a physical outcome. An exact-identity gateway ACK
may settle an outcome_unknown claim before the API records sent; API finalization
does not overwrite it. The Control page explains unknown delivery without a
retry button, including on mobile without horizontal scrolling.

Evidence: fresh PostgreSQL with all93 migrations,12 concurrent callers yielded
one callback publication; terminal/pending/expired/cross-tenant rows yielded none;
a real child process exiting73 after its durable claim, lost publish acknowledgement and cancelled finalization retained
unknown state without replay. The claim race/child-exit test passed3 repeats
under the race detector. Early ACK survived API finalization. Full fresh
Go suite passed. Compiled ingest with a certificate-required local broker,
CN-scoped generated ACLs and two reconnects passed wrong-topic rejection and
exact-topic unknown-claim ACK settlement. These are synthetic replies and
callbacks, not output commands to equipment.351 web tests and production build
passed. Built UI screenshots with synthetic API responses were inspected at
1400x1000 and390x844. The first phone rendering hid status in a horizontal table;
the revised card rendering shows the complete warning.

Two initial full local runs failed the previous four-eyes test's failed-or-sent
expectation. That expectation now allows conservative outcome_unknown instead
of asserting that a publish error proves no delivery; the full fresh suite was
rerun successfully. No broker failure is silently retried or called acceptance.

Remaining: edge replay memory is process-local and resets on restart. MQTT QoS1
can redeliver after broker/client faults. The existing MQTT publisher still has blocking connect/publish waits rather
than a context-bounded send; no bounded-delivery claim follows. The server claim
is not an exactly-once actuation guarantee, and no real actuator or safe-retry proof was exercised.
Report/flow/notification effects, persistent edge replay protection, independent
hazard review and measured physical outcomes still need their own work. There is
no new automatic retry, command enablement or owner deployment in this slice.

Exact60f97e794aeba60c8433c61bf221de815350b509 validation subsequently completed:
CI43415919898 all4 jobs pass and native43415964761 all3 jobs pass, Linux46m30s.
Raw provider milestone assertions were inspected: forced rollback, released-tool
fresh recovery, committed original-HBA release loss and final settled recovery
passed. The819173-byte/6348-line Linux raw log is retained; only targeted test
and transition evidence was inspected, not every Docker trace line. Windows
service lifecycle and PowerShell contracts pass within their stated limits.
This does not explain the c743 red or prove the intermittent failure corrected.
The diagnostic predicates were unchanged; no failed facet was observed here.
- https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43415919898
- https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43415964761

## Local bounded command transport, 13 November 2026, 19:32 IST

Unpublished follow-up to exactd905. Commands previously used the shared retained
publisher's synchronous Connect/Publish token waits, without the caller's
cancellation boundary. The local change uses a dedicated clean-session,
non-retained QoS1 attempt, disables connect retry and automatic reconnect, and
bounds the attempt to15seconds or the caller's earlier deadline. Context-aware
dialing preserves configured proxy behavior; a proxy without context-aware
dialing is refused. TLS still requires the configured CA, client certificate
and hostname verification. Cancellation closes this attempt's actual socket,
including missing CONNACK/PUBACK; it does not disconnect the shared publisher.
The socket deadline also bounds stalled TLS/MQTT handshakes and writes.

Uncertainty remains uncertainty. A cancelled or timed-out attempt retains its
committed outcome_unknown claim and is not automatically re-armed. This bounds
the caller/connection, not device execution; packet delivery can precede a lost
acknowledgement. Existing non-command retained publication is unchanged.

Local proof: real loopback MQTT handshake fixtures, three race-detector repeats,
cover cancellation before CONNACK, cancellation after PUBLISH, missing PUBACK
at the deadline, ordinary success, certificate-required TLS success and refusal of wrong
hostname/missing client certificate. Socket
closure and explicit no-retry/clean-session options are checked. A fresh real
PostgreSQL test composes production dispatchCore, durable claim and a real
socket with withheld PUBACK: cancellation returns unknown, the socket closes,
the database stays unknown and a later dispatch refuses the existing claim.
Full fresh Go suite passes with the compiled-ingest mTLS pipeline.

A new real generated-ACL test initially failed to observe cmd delivery despite a
PUBACK. Investigation confirmed the API service CN is deliberately allowed only
diag/scan publication by the default generated secure ACL, not cmd publication.
That restriction is preserved. A same-publisher cmd/diag/scan barrier now proves
cmd delivery absent while allowed requests arrive; a separate dedicated
one-shot attempt succeeds on an allowed diagnostic topic with no executor.
The first failed local full run is retained. A second full fresh run passes
with the explicit denial and allowed-topic assertions. Do not call a PUBACK
proof of ACL permission, gateway receipt, actuation or measured outcome.

This is not permission to widen the secure ACL or enable output commands. The
secure generated-ACL command path remains unsupported, physical actuation
safety gates remain open, and no owner gateway or real equipment was involved.
Currentd905 native/CI acceptance does not cover this unpublished local patch.

Exactd905 validation has since completed: general CI43426162565 all4 jobs pass;
native43426236306 all3 jobs pass, Linux42m47s. Targeted raw assertions inspected
include provider rollback, lost-cleanup and committed-release fresh recovery.
The817410-byte/6327-line Linux raw log is retained, not every trace line read.
This validates that snapshot's synthetic fixture scope, not this later local
transport change or the unexplained c743 failure's correction.
- https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43426162565
- https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43426236306

## Persistent edge command admission candidate, 13 November 2026

Local follow-up, UNPUBLISHED. A synthetic reproduction reconstructed the gate
between deliveries and observed two simulated effects for the same request ID.
The previous map was process-local, not restart replay protection. New runtime
command modes require a sibling `queue_path.commands.sqlite` journal before the
MQTT command listener starts. Existing identity, configuration and telemetry DB
are not rewritten; empty command mode still rejects all effects. No command
mode, write allowlist, discovery or generated broker ACL is enabled or widened.

A validated envelope claims its request ID in a SQLite WAL transaction with
synchronous FULL BEFORE the actuator is called. Independent store connections
serialize claims; a failed/uncertain commit, closed/corrupt/busy store, capacity
limit or backwards persisted clock never falls back to the memory map. An abrupt
process exit after claim retains consumption, even if no effect happened. This
is conservative at-most-once admission until expiry, not an effect transaction,
exactly-once execution or a safe retry. Duplicate arrivals are refused locally, never replayed. Negative gate/storage,
no-actuator, cancellation/expiry and actuator-error observations are no longer
published as terminal rejected/failed ACKs: the old ingest maps those to failed,
which could misstate a prior effect after ACK loss or partial IO. Runtime logs
retain the local observation; the server stays sent/unknown awaiting trustworthy
evidence. This conservative loss of terminal refusal feedback is intentional, not
an exactly-once or successful-execution claim. Older edge negative ACKs remain
accepted by the server; upgrading this edge does not reinterpret history.

Expired claims are pruned only in the same transaction that advances a durable
clock high-water mark. A backwards clock is refused until caught up, preventing
an expired-and-pruned claim from becoming valid again after wall-clock rollback.
The journal caps live claims at100000 and request IDs at256bytes; full storage
refuses additional commands rather than dropping protection. WAL/SHM files are
part of SQLite's durability boundary. Deleting, losing, restoring an older copy
or moving the journal can lose history. No disk-loss, adversarial file rollback,
Windows ACL assurance or hardware durability proof is claimed. New file creation
uses0600 on Unix; inherited Windows ACLs still need deployment review.

Storage wait time is deducted from the remaining command lifetime before an
actuator starts, with a remaining-lifetime context for driver IO. Cancellation
cannot undo a write already sent. Multi-value/trailing JSON is refused. Existing
local actuator/write restrictions remain separate and unchanged. Policy-version
pinning is not implemented by this admission gate; earlier security-table wording
claiming it is corrected rather than treated as evidence.

Local evidence currently includes actual SQLite close/reopen;12independent
connections racing one request; real subprocess exit73 after committed claim
before actuation and exit74 after a synced simulated-effect marker; corrupt/closed/busy store refusal; expiry pruning then clock
rollback refusal;100000-entry cap; WAL/FULL settings; expired-during-claim and
already-canceled contexts; and composition with the actual Modbus actuator using
a FAKE writer. No equipment or wire writes. Race3 component tests and the full edge
suite pass. Fresh PostgreSQL server suite passes. Rebuilt edge/ingest pairing,
generated-ACL mTLS/unknown-ACK and source-apply/110reading pipelines pass. The
first pipeline invocation omitted this local broker binary's private shared-library
path and could not start it; the corrected invocation passes on another fresh DB. Windows-amd64/Linux-arm64
crossbuilds compile only, not native installation or final GUI/package acceptance.

### Separate c402 remote bounded-transport acceptance

Exact `c402dd140a05b4435115c87cede5b61b4c46d63c` completed general
CI43439566574 all4 jobs and native43439660828 all3 jobs, Linux51m18s.
Raw832349bytes/6464Linux lines retained; targeted provider transition/assertion
records were inspected, not every Docker trace. Forced rollback, lost host/local
cleanup fresh recovery, lost original-HBA-release acknowledgement and final
settled recovery without reviewed-schema replay pass. Both Windows jobs pass
scoped lifecycle/contracts. Go raw explicitly confirms default secure API cmd
PUBACK without delivery, allowed diag one-shot transport without executor,
mTLS/compiled-ingest reconnect/unknown ACK isolation and real Valkey transport.
This accepts that exact component snapshot only, not this later persistent-edge
candidate, full compatibility, equipment, owner upgrade or enterprise readiness.
The c743 failure remains unexplained, not proved fixed by another green run.
- https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43439566574
- https://github.com/abhisekrath00-ux/iot-platform/actions/runs/43439660828

## Real dashboard-package verification candidate, 13 November 2026

Local follow-up to24cb, not a release or owner update. Previously the download
handler had fake-MZ fixture bytes, separately from the real package build. New
`scripts/test-edge-package-download.sh VERSION` builds all ten actual artifacts
and explicitly opts into `TestRealBuiltEdgePackagesDownload` using absolute
paths (Go runs tests from the package directory). A loopback TLS HTTP server
wraps the production inventory/download handler in real JWT signature/expiry
middleware. It downloads all ten files, checks exact byte equality against the
build, manifest version/size/SHA, headers and PE/ELF machine architectures,
refuses missing/invalid/expired/empty-tenant credentials, and rejects corrupt or
missing packages. The native Linux tarball's `-version` exits with the expected
build label without installing. This is not full session/revocation middleware,
code signing or publisher provenance. Shared installers intentionally have the
same bytes across tenants; the inventory is authenticated, not personalized.

Browser downloads now receive the selected inventory size/SHA and verify both
before creating an object URL or invoking save. Changed bytes, wrong size,
invalid inventory or unavailable WebCrypto fail closed. Verification therefore
requires a secure browser context (HTTPS or loopback); an insecure remote HTTP
lab does not silently skip it. This compares against the loaded inventory,
not an independent signature or safe-to-run guarantee. A server publishing a
new build between inventory and download causes refusal until the user refreshes.
The server also rejects trailing JSON/garbage after its single manifest object.

Optional `TEST_EDGE_PACKAGE_BROWSER_SCRIPT` runs the repository browser harness
as a child of that live handler test; it needs a supplied Playwright/Chrome and
built web output, and contacts loopback only. Local actual Chrome proof used
that production build, synthetic shell identity, and loopback proxy to the real
TLS/JWT handler. The browser saved the8,145,408byte Windows x64 EXE; an independent
hash matched the build. Flipping one byte AFTER handler verification produced
a visible SHA256 error and no second save. Desktop and390x844 action/error
pixels were inspected. The first long mobile element screenshot included fixed
shell overlays; final viewport screenshots show action and refusal separately.
No installer/UAC/signing/Windows GUI/enrollment/service change or equipment was
executed. The optional browser run does not contact an owner server/account.

Local evidence: real ten-artifact handler tests under race detector3repeats pass;
356web tests and production build pass. First harness invocation used a relative
path from the wrong Go working directory and failed to find its manifest; the
absolute-path wrapper passes. First TypeScript build rejected a test mock's
static method type; the typed mock and subsequent full build/tests pass. These
failures are retained as harness/type corrections, not product acceptance.
`test-edge-package-browser.cjs` is opt-in, not a claim that general CI runs
Playwright. Full fresh server suite and current exact remote validation remain
required before publication acceptance. Existing native24cb evidence is a
different exact snapshot and must not be silently inherited.

The joint handoff still needs a production secure-update entry with complete
runtime/background and previous-image compatibility, final matching server and
installer version, target Windows GUI/install/pair/source/test/save/apply/recent
reading checks, and physical/deployment acceptance. No optional Modbus mapping,
command ACL, owner setup, main branch, release or paid resource was changed.

## Open ingest-derived durability gap (2026-11-13)

The compiled ingest commits telemetry before position tracking, rules and flow
work. These steps are not one transaction or a durable outbox. If the telemetry
INSERT succeeds but a later derived operation fails, an exact replay with the
same `(event_id, observed_at)` is discarded before derived work. Restart does
not recover that missing work. Retained-list and HTTP-write compatibility
checks do not cover this gap. The production secure-update/full-background
acceptance gate stays closed.

`TestIntegrationCompiledIngestDerivedWorkGap` is a characterization of this
OPEN defect, not an assertion that ingest is durable. It starts the actual
compiled ingest and a disposable plaintext loopback broker against a disposable
PostgreSQL database. A trigger fails only the synthetic flow's run INSERT after
telemetry has committed. The test removes the fault, restarts ingest, replays
the identical event, then sends a unique below-threshold event as an ordered
barrier. Telemetry has two rows, the barrier has a derived run, and the missing
original derived run stays absent. No enabled notification channel, HTTP node,
function node or actuator is supplied. This proves one specific failure window,
not every rule, position, scheduling, notification or crash behavior.

Local race-enabled repetitions reproduce the gap. The first fixture attempt
accidentally regenerated `observed_at` on replay, which inserted a different
composite key and did not test exact deduplication. Freezing the envelope's
observation timestamp corrected the fixture. General unit tests skip this
opt-in process test; the existing compiled-ingest/mTLS pipeline test invokes
it as a separately named plaintext-loopback subtest, without changing workflow
permissions, runners or guards. A green subtest means the defect was reproduced.

Recovery is not enabled by these tests. Blind retries can repeat an external
notification or physical effect. A safe follow-up needs durable admission with
bounded recovery, explicit failure/uncertainty handling and per-effect replay
semantics, plus candidate and previous-image background compatibility evidence.
No existing command/ACL restriction, owner installation, main branch, release
or production secure-update availability changes here.

### Refuse flow notification scheduling when run recording fails

A separate real-PostgreSQL regression showed another unsafe branch: telemetry
flow evaluation logged a failed `flow_runs` INSERT, then still scheduled its
notification goroutine. A recording-only notifier received the synthetic
"reading 90" notification despite zero run rows. Evaluation now stops that
flow before scheduling notification dispatch when the INSERT fails, matching
the existing scheduled-flow guard. Healthy recorded flows still reach the
recording stub. No actual mail, webhook or actuator is used in this test.

`TestIntegrationFlowRecordFailurePreventsNotification` fails against the prior
code with the observed stub call and passes with the guard. Race-enabled
repetitions also cover existing latch rearming and cooldown suppression. The
negative dispatch check is bounded to300ms, followed by a healthy95-valued
control and a database record assertion; it is not an indefinite delivery
absence proof. The run's existing `notified` label still means scheduling, not
a recipient receipt.

This guard does NOT fix the missing-derived-work window above. It does not
add retries, a durable work queue or a new schema. Graph evaluation can perform
HTTP/context/control work before run recording, and delayed goroutines can be
lost after a successful record. Those remain explicit recovery-design gates,
as do exact candidate/previous-image background compatibility and owner update
acceptance. No command or automatic-output policy is widened.

### Position-source read failures are not empty configuration (2026-11-14)

The position tracker previously converted every source-config SELECT failure
into a successful empty configuration cached for a minute. Real-PG cancellation
returned success; a subsequent healthy reading could silently skip tracking
until cache expiry. Its cache also used device ID alone: a genuine negative
lookup under another tenant could suppress the owning tenant's later readings.
Both regressions fail on the preceding code.

The tracker now caches only a successful read or a genuine tenant-scoped
not-found result, keyed by `(tenant, device)`. Cancellation, lock timeout and
other database errors are returned without creating an empty cache entry. A
healthy reading immediately reloads after the failure without Reset or waiting
for TTL. Existing positive cache entries still have the documented one-minute
configuration TTL. A foreign tenant cannot reuse the owner's cached source.

`TestIntegrationPositionConfigReadFailure` uses a cancelled context and a real
exclusive table lock with a100ms query deadline, releases the fault, and checks
freshly paired coordinates/next latitude. The tenant-scope regression checks
foreign negative-cache isolation, no cross-tenant positive-cache reuse and a
genuine unknown-device no-op. Five race repetitions also cover existing source,
freshness and position-retention behavior. No live device or owner location is
used; coordinates are synthetic database records.

This is not durable position recovery. Previously lost readings are not
replayed; axis updates and trail recording are still separate operations, and
no journal or effect retry is added. The broader missing-derived-work and
secure-update/full-background/previous-image acceptance gates remain open.

### Open MQTT-to-database admission gap (2026-11-14)

The compiled ingest has a second, earlier durability gap: when a telemetry
INSERT fails, its callback logs the error and returns normally. The MQTT client
then acknowledges that incoming QoS1 message. Publisher-to-broker PUBACK is
already a different boundary; neither acknowledgement proves a database row.

The existing `TestIntegrationCompiledIngestDerivedWorkGap` now observes actual
subscriber wire packets through a loopback forwarding proxy. A scoped trigger
refuses only a synthetic event's telemetry INSERT. The test checks the real
ingest error, matches its subscriber PUBACK to that event's incoming packet ID,
and confirms zero stored rows. After fault removal, ingest restart and a unique
ordered-barrier event's derived run/PUBACK, the refused event is still absent
and its observed delivery count is one. This is a bounded observation of the
current clean-session configuration, not a proof of no redelivery forever or
of every broker/persistent-session policy. All traffic stays in a disposable
loopback fixture; no enabled notification channel or actuator is supplied.

Three local race repetitions reproduce the admission and post-commit derived
record gaps together. The existing mTLS pipeline invokes this separate
plaintext-loopback characterization; the wire proxy is not extra TLS proof.
A passing characterization means the defects remain reproducible, NOT reliable
admission or recovery acceptance. No MQTT acknowledgement behavior, session,
ACL, schema or effect retry is changed by this evidence slice.

A production recovery design must separately bind durable admission to its
acknowledgement boundary, preserve bounded pending work across failures and
classify effect uncertainty before retries. Disabling automatic ACK alone is
not a complete solution: clean-session loss, inflight backlog, shutdown and
broker persistence still need actual failure tests. Existing exact migration93
and candidate/previous-image acceptance gates must not be weakened to hide a
new journal or runtime change.

### Unwired PostgreSQL admission candidate (2026-11-14)

`internal/ingestjournal` prepares a bounded admission primitive. It is NOT
called by compiled ingest, API telemetry or product startup. Its candidate SQL
is outside the migration directory and is installed only by the disposable
integration fixture. The production migration ledger and exact93 upgrade gate
stay unchanged. No broker ACK, session, ACL, worker, lease, effect or retry is
activated. Both open runtime durability defects above still reproduce.

The candidate commits a telemetry row and its immutable pending-envelope record
in one database transaction. It canonicalizes UTC microsecond timestamps to the
existing global `(event_id, observed_at)` key and normalizes negative zero.
Exact journal replays return without re-inserting raw telemetry or rearming
work; changed payload/tenant collisions fail. Existing telemetry with no journal
is refused rather than inventing a new pending action whose prior effects are
unknown. A tenant-scoped read checks envelope integrity and routing columns.

A candidate-wide advisory transaction lock serializes admission and enforces a
100,000-record hard cap including all retained records. There is no pruning or
retention policy yet: filling the cap refuses new admission. This intentionally
conservative prototype is NOT throughput acceptance. Caller cancellation bounds
lock waits; any uncertain commit error requires reconciliation using the exact
same envelope, never inference that a write failed. Pending means admission
intent only, not permission, claim, derived completion or delivery.

Real-PG tests cover exact replay, changed payload/tenant refusal, microsecond
and timezone equivalence, independent fresh-pool reopen,12 concurrent same-key
admissions with one winner, failure of the second INSERT rolling back telemetry,
legacy-row refusal, raw-telemetry deletion without journal replay, cancellation,
12 contenders for the last capacity slot with one winner/11 refusals, corrupt
pending evidence and missing candidate table refusal without partial telemetry.
Three race repetitions pass locally. Reopening a pool alone is not process-kill,
commit-ack-loss, disk-failure or database failover acceptance. The separate
process-boundary fixture below covers only its stated transaction cases.

The journal retains the reading, not a reviewed rule/config version or effect
plan. No work executor exists. Integration still requires durable MQTT admission
and persistent-session/backpressure/shutdown tests, explicit staged migration
and previous-image compatibility, configuration binding, effect uncertainty and
operator recovery controls. This candidate does not enable production Update
or the held server/dashboard installer handoff.


### Unwired admission crash and one-attempt state model (2026-11-14)

A separate process-boundary fixture now runs the real candidate in child OS
processes through a PostgreSQL protocol forwarding proxy. Killing the child
before forwarding COMMIT leaves neither telemetry nor journal row. Killing it
after PostgreSQL emits COMMIT CommandComplete but before that response reaches
the child leaves exactly one pair. Dropping that committed response instead
returns an explicit uncertain-result error. Separate-process exact retries
reconcile absent/committed evidence without another admission. These are real
process kills and committed-response-loss cases, not fresh-pool simulations.
The proxy is a disposable plaintext fixture, not a TLS, disk-loss, database
failover, compiled-ingest or MQTT persistence test.

The candidate-only SQL and Go API now model `pending -> executing -> completed`
or `pending -> executing -> outcome_unknown`. A claim row lock admits at most
one random attempt ID. Every terminal checkpoint requires the matching tenant,
event, timestamp and attempt; canonical envelope integrity is checked before
transition. Completed means an explicit internal checkpoint, never receipt or
physical actuation. Neither terminal state can be claimed again or overwritten
by a late callback. There is no clock-based lease, expiry, automatic requeue,
takeover or cleanup. All retained states still count against the same hard cap.

A child killed after its claim commit but before receiving the response leaves
`executing` evidence on a separate connection. Another claim is refused; an
explicit matching-attempt quarantine makes it terminal `outcome_unknown` and
late completion/replay cannot rearm it. Twelve concurrent claimers yield one
winner; twelve competing completion/quarantine calls yield one terminal winner.
Tests cover foreign-tenant and wrong-token refusal, both terminal states,
corrupt-envelope refusal, cancelled claim and raw-deletion replay preserving
state. Three race repetitions pass locally. The first extended fixture failed
because its row counter required `pending` after explicit quarantine; the state-
aware assertion was corrected. No product failure was hidden or fixed there.

This state model has NO executor, immutable config/version binding, per-stage
plan, effect idempotency contract or operator recovery UI. It cannot safely run
or retry existing flow HTTP, notifications, control or context increments. SQL
remains outside migrations and product startup; exact93 guards and existing
runtime paths are unchanged. Both runtime durability gaps remain OPEN. Secure
Update, final matching installer, full-background and previous-image acceptance
remain separate held gates, not implied by these candidate tests.


The first remote process-fixture run on `c4dad0c` failed during SCRAM SASL
sign-in, before any COMMIT boundary: the proxy decoded authentication `p`
frames using the wrong password-message layout. Local trust-auth tests had
missed this harness defect. The corrected proxy forwards bounded PostgreSQL
frames byte-for-byte, inspecting only query/parse COMMIT and server COMMIT
completion. Unit tests preserve SASL initial/continuation and password frames
and refuse invalid/truncated lengths. Three real-PG race repetitions now pass
with an explicitly SCRAM-authenticated disposable role, including every process
boundary and one-attempt test. Authentication is not bypassed or weakened.
The failed remote run's downstream MQTT/mTLS/Valkey/edge steps were skipped;
it provides no acceptance for those paths. This correction changes only the
fault fixture, not product admission, work states, transport or migrations.

### Unwired published-flow evidence and static effect inventory (2026-11-14)

The admission candidate can now prepare evidence for ONE enabled published flow.
A single PostgreSQL statement joins its published-version pointer to the same
flow and tenant, requires published status, and captures version ID/number,
flow name and exact stored definition. The retained JSON bytes bind that data
to the canonical complete telemetry envelope and a versioned evidence policy.
A SHA256 detects substitution against the caller-retained original digest.
The digest is NOT a signature, permission or proof of who authored the data.

Inspection validates the current flow grammar and exact input stream without
calling Exec, a notifier, HTTP, context store or control requester. Every graph
node is conservatively inventoried, including conditional branches; this is
not an evaluated path or a per-occurrence effect plan. Split/join can visit a
node more than once. Unknown fields/node kinds fail closed. Legacy linear
notification flows are covered too; scheduled inject flows are outside this
telemetry-input candidate.

The inventory names external notifications, HTTP GET and POST (GET is not
assumed replay-safe), mutable context reads, context set/increment writes,
sandbox computation and control requests. Control is not assumed approval-only:
existing automatic alarm-output policy can dispatch after a request is raised.
It also names live flow-run history, notification channels/targets, feature and
egress policy, control policy/rate/pending state, context ordering, delayed
wall-clock dispatch and process-local rate limits as unresolved dependencies.
A pure computation upstream does not make a notification flow replay-safe.

Real-PG tests retain old evidence across publish-pointer/name changes, assert
new captures change, reject disabled/archived/cross-tenant versions and wrong
input streams, ignore mutable draft definition fields, and produce no flow-run
record. Unit cases bind tenant/event/time/value/device/point, preserve canonical
time equivalence, reject altered bytes/digests/unknown policy or grammar, and
classify the known effect nodes. Three local race repetitions pass.

This is PARTIAL configuration evidence, not complete immutable configuration
binding. Snapshots are not stored with admissions or required by Claim. Rules,
position tracking, live dependencies, exact side-effect occurrence identities,
revocation/authorization checks and operator recovery remain unresolved. No
product caller, migration, executor, automatic retry or MQTT ACK/session change
is added. Both runtime durability gaps, exact93 previous-image acceptance and
the combined secure-server/fresh-dashboard-EXE handoff remain open gates.

### Unwired retention of one flow-evidence selection (2026-11-14)

A separate `flow_binding_candidate.sql` prepares a candidate-only evidence table,
never a product migration/startup install. Its primary/foreign keys allow one
retained flow snapshot per existing admitted event. This intentionally cannot
represent all matching flows or the complete ingest configuration. It retains
up to 128 KiB per admission in addition to the bounded admission record; that is a
large worst-case storage cost, not an accepted production retention design.

BindFlowEvidence validates the exact input-bound evidence and locks its existing
tenant-scoped admission row, serializing with candidate Claim. New evidence can
be attached only while pending. An exact retained replay is inspection only in
any valid state; it cannot rearm work. Changed input/configuration, foreign or
corrupt evidence and late new bindings are refused, never overwritten or fixed
silently. Commit errors are uncertain and require exact evidence reconciliation.
ReadFlowEvidence joins both tenant identities and validates the retained bytes
against the canonical admission, not the latest mutable flow version.

Three real-PG race repetitions cover 12 simultaneous same-evidence bindings with
one inserted record, 20 concurrent bind-versus-Claim orderings per repetition, independent-pool inspection, changed input/config refusal,
terminal exact replay without rearming, late new-binding refusal, injected
storage failure with no half record/admission change, recovery after the fault,
corruption refusal and cancellation. No flow-run record or external effect is
created. Pool reopen is not process-kill/commit-ack-loss/disk/failover proof.

Claim is unchanged and still works WITHOUT a binding: this is a tested boundary,
not a new execution gate. Telemetry admission and configuration capture/binding
are separate operations, so publish changes between them remain an unresolved
window. All mutable dependencies and multi-flow/rule/position binding remain
open. No runtime caller, worker, retry, ACK/session change, additive migration
or owner rollout is enabled. Full background/previous-image and joint fresh
installer/server handoff acceptance remain blocked, not waived by retention.

### Published-flow loader identity/status fences (2026-11-14)

Inspection of the real telemetry and scheduled loaders found they joined a flow
only to its published-version pointer ID. The schema's single-column foreign
key does not ensure that the version belongs to the same flow or tenant, or
that its status is still published. Synthetic malformed DB rows demonstrated
that draft/archived, foreign-tenant-version and other-flow pointers could create
a run; native and Node-RED exports also returned those definitions. This is a
lab finding, not evidence of a malformed pointer or disclosure on an owner site.

Both runtime loaders and both published export queries now additionally join
same flow ID, same tenant and published status. These are fail-closed selection
checks, not a new schema, background worker, effect retry or configuration
snapshot guarantee. Correctly published matching definitions still execute and
export; disabled flows still export but do not execute. A foreign caller cannot
export another tenant's flow. Draft editing/export semantics elsewhere are not
redefined by these published-selection checks.

The new real-PG regression fails against the former queries for each malformed
pointer, and passes three race repetitions after the checks, for both telemetry
and scheduled definitions plus both export formats. All notification channels
are absent and the notifier is a recording-free stub; no external delivery or
device effect is supplied. Both runtime durability gaps and combined owner
update acceptance remain open.

### Stored-definition publish validation and serialization (2026-11-14)

Publish/rollback formerly looked up the selected version ID, separately read its
stored definition for the feature gate, and only then opened the transaction
that changed statuses/pointer. A failed definition read or JSON decode skipped
the gate. A real-PG regression demonstrates a syntactically valid but invalid
stored definition being published by those queries. This is a synthetic fault
finding, not evidence of malformed owner data or outside exploitation.

Publish/rollback now lock the tenant-owned flow and selected same-tenant/flow
version in one transaction. The exact locked stored definition must decode,
validate and pass the existing HTTP/control/function admin/feature/code checks
before changing any status or pointer. Feature lookups use that transaction's
connection, not another pooled connection while locks are held. Update row
counts are checked. Per-flow locking serializes competing pointer changes and
only that tenant's versions are archived. No execution or dispatch occurs here.
These checks do not freeze mutable feature policy for later execution or supply
a durable work/config snapshot. A commit failure is still an uncertain result;
inspect the flow/version state before another publish attempt.

Three local real-PG race repetitions cover invalid stored array/object/unknown
step refusal for publish and rollback without pointer/status change, injected
pointer-update refusal rolling back status changes, ten pairs of competing
publishes with one current published version and matching pointer, and normal
rollback. Function/HTTP/control feature-off admin and enabled-feature operator
are refused; enabled-feature admin publishes configuration using a one-connection
pool with a bounded request context. No evaluator, notification client or device
is invoked, and flow_runs remains empty. This is local transaction acceptance,
not crash/commit-ack-loss, full owner deployment or either durability-gap closure.

### Isolated candidate subscriber admission boundary (2026-11-14)

A separate test-only child process combines candidate Admit with an explicit
manual subscriber PUBACK, a stable client ID and a non-clean MQTT session. It is
NOT compiled ingest or a new product option/worker; it does not change production
MQTT configuration, topic validation, ACK/session behavior, schema or effects.
The harness supplies complete synthetic envelopes on a disposable loopback topic,
not the production envelope resolver or broker identity/ACL path.

A real loopback broker and packet-decoding forwarding proxy observe the
subscriber's actual PUBACK separately from publisher-to-broker acceptance. A
scoped trigger refuses a telemetry INSERT: the callback reports failure, neither
telemetry nor pending record exists and no subscriber PUBACK is observed. Killing
that child, removing the fault and reconnecting the same persistent subscriber
redelivers the input, commits one telemetry/pending pair and then emits PUBACK.

For another input the child stops after successful Admit but before ACK. The
parent confirms the committed pair and no ACK, kills the process, marks its
single candidate attempt outcome_unknown, then restarts the subscriber. Exact
admission replay is acknowledged without adding telemetry/work or rearming the
terminal attempt. An ordered unique barrier and three readings published while
the subscriber is offline are each admitted/acknowledged once on restart.
These are a tiny bounded queue experiment, not backlog capacity acceptance.

Three local real-PG race repetitions pass. A fresh-DB compiled-ingest mTLS suite
also passes with this separate plaintext candidate experiment as an explicitly
named subtest. That subtest is NOT extra TLS proof. The same run still reproduces
BOTH open defects in actual production ingest. This initial variant keeps its
broker alive with in-memory session persistence only.

A separate candidate test variant enables Mosquitto file persistence in a
disposable directory. After the subscriber stops and three readings enter its
offline queue, the test gracefully terminates the broker, requires a nonempty
persistence file, and starts a new broker process using the same config/data.
The subscriber reconnects and each queued input produces one pending pair and
one observed PUBACK. Three real-PG race repetitions pass; the explicitly named
CandidatePlaintextGracefulBrokerRestart subtest also passes in the fresh-DB mTLS
suite. That experiment remains plaintext and test-only, not extra TLS proof.
Broker shutdown is bounded by a timeout, not an unbounded wait.

Graceful broker file reload is not abrupt broker-kill/power-loss/fsync/disk-full
acceptance, a production persistence configuration or a safe shutdown policy.
Shared subscriptions, stable client-ID allocation for replicas, backpressure,
sustained load, MQTT identity and full config/effect binding remain unaccepted.
Candidate evidence does not close either runtime durability gap or enable the
held owner update/server/fresh-installer handoff.

### Candidate broker checkpoint versus abrupt process kill (2026-11-14)

A third, separate plaintext test-only variant enables broker file persistence
with automatic saves explicitly disabled. With the candidate subscriber offline,
three queued readings are checkpointed using broker SIGUSR1; the test waits for
a nonempty persistence file modified after that request. It then publishes a
fourth input and observes publisher-to-broker acceptance, without another save,
and SIGKILLs the broker. A new broker process on the same config/data reloads
the session and three checkpointed readings: each produces one candidate pending
pair and subscriber PUBACK. The publisher reconnects and sends a unique ordered
barrier, which is admitted and ACKed. The fourth, uncheckpointed input has no
subscriber delivery, database pair or ACK. This is an intentionally reproduced
OPEN CANDIDATE TRANSPORT GAP, not a production incident or default-policy claim.

Three local real-PG race repetitions pass for both graceful and kill variants.
The separately named CandidatePlaintextCheckpointedBrokerKill subtest passes
inside the fresh-DB compiled-ingest mTLS suite but is NOT additional TLS proof.
This accepts only checkpointed broker process recovery on the same local files;
it does not accept general abrupt crash, power-loss/fsync, disk-full, replicas,
capacity or production MQTT/persistence settings. Publisher acceptance cannot
be promoted to durable database admission by the candidate journal alone. No
runtime option, broker config, schema migration or worker is added. Both actual
production durability defects and combined owner-update/installer gates stay open.

The first remote graceful-restart run (7f1d1ce,43593455945) failed: its CI broker
launcher mounted the entire fixture directory read-only, so no persistence file
was created. Local native-broker acceptance had not covered that launcher.
Valkey and edge steps after the failed mTLS step were skipped, not accepted.
The corrective harness uses a dedicated writable broker-data submount while
keeping config/certificates read-only. Explicit container-ID-based broker
signals distinguish killing the actual broker from killing the Docker client;
checkpoint-kill requires native SIGKILL or container exit137. Native-broker race
and fresh-suite checks do not by themselves accept this Docker correction; the
next exact remote run must execute the named tests and downstream steps.

### Separate staged processing schema path (2026-11-14)

The corrected f5a337d CI43599337939 is all-four green. Both graceful broker file
reload and checkpointed SIGKILL subtests execute under the corrected Docker
launcher; Valkey and edge tests/cross-builds previously skipped now pass. This
closes the fixture portability issue, not the documented unsaved transport loss
or either actual production durability defect.

The next product-path prerequisite is a separately embedded, staged processing-v1
schema. It is NOT in server/migrations, so normal API startup and the existing
Update adapter still package exactly93. setupctl has distinct inspect-staged-
processing/apply-staged-processing actions; the latter requires an explicit
staged_processing_v1 maintenance acknowledgement, a readable exact93 catalog,
exact core ledger/object checks, bounded shared migration lock and no other
current database clients. Acknowledgements are not owner permission or proof
that an external client cannot reconnect. The current Update adapter never calls
these actions. No API/ingest startup applies this SQL or activates processing.

One additive table binds bounded immutable input/plan bytes, digest, versioned
policy and pending/executing/completed/outcome_unknown attempt state. A separate
catalog checks embedded SQL bytes and exact columns/constraints/indexes; unknown
ledger entries, unrecorded objects, altered core/staged shape and extra triggers
fail closed. DDL and the94 ledger entry commit together. A commit error requires
fresh inspection; no delete, schema downgrade or restore action is provided.
The current exact93 operator still REFUSES94, as intended, rather than silently
accepting a widened Update contract. The extracted core shape reader preserves
its existing93 comparison; its full regression suite runs unchanged.

Three local real-PG race repetitions pass for staged apply/inspection, repeat
inspection, legacy93 refusal, injected ledger failure with all DDL rolled back,
retained identities/source config, unknown/altered object refusal, other-client
refusal and cancellation. An optional local script builds the exact bfe5d89
previous API and current API/setupctl. The actual local staged operator applies94
in an isolated DB between stopped API processes. Previous API before94, current
API on94, previous API on94 and current again boot successfully and perform
JWT-authenticated retained gateway/profile/device reads plus HTTP telemetry
write/retry, retaining four unique readings. The new processing table stays empty
and both runtime_accepted and processing_enabled remain false. This is limited
actual-binary/default-path compatibility, NOT immutable-image/full-background,
backup/restore, complete rollback acceptance, runtime worker or effect recovery.

The staged table is a prerequisite, not a worker, complete configuration plan or
safe execution decision. Complete input identity/config/occurrence binding,
transactional internal stages, one-attempt external effects with visible unknown
outcomes, execution-time revocation, session/backpressure/shutdown and end-to-end
admission receipt remain required. No automatic external-effect retry is added.
Both actual runtime durability gaps and combined owner-server/fresh-EXE handoff
remain open. Nothing in this path changes existing deployment authority.

### Default-off product admission and retained planning quarantine (2026-11-14)

`internal/ingestprocessing` now implements the actual processing-v1 admission
operation against the separate staged94 table. No startup caller, MQTT handler,
HTTP ingest endpoint or Update path calls it. A zero-value Engine refuses before
DB access. Enabled instances exist only in isolated acceptance tests.

Admission validates a bounded reading with an explicit stable timestamp and
commits telemetry plus its retained configuration selection/plan together in one
serializable transaction. Conservative global admission serialization, SQL/lock
bounds and a100000 retained-row cap fail closed; serialization or commit errors
require reconciliation, not external-effect retries. Legacy telemetry without a
plan is not backfilled. Conflicting identity/payloads refuse. Exact duplicates
return the first retained plan/state before reading today's configuration, even
when the state is outcome_unknown, config has changed, or capacity is now full.

The single snapshot selects tenant/device/gateway binding, position-point config,
maintenance decision, bounded tenant feature policy, every enabled rule and flow
with its exact published binding/definition, and all tenant channels including
disabled ones. Cross-tenant/broken published pointers do not silently disappear.
Limits:128 rules/flows/channels each,64 features,64KiB per definition,8192-byte
channel targets,1024 derived occurrences/reasons and256KiB total plan. Oversized
selection refuses the entire admission, with no telemetry-only commit.

Only fully classified stateless flow nodes are evaluated to derive occurrence
intents; HTTP/context/control/function/rate-limit nodes are classified BEFORE
Exec and never run. Position/alert transactions, history/scoped rules, flow
latch/cooldown and unsupported adapters are explicit durable planning quarantine,
not skipped success. A blocked stage prohibits execution of the entire plan.
The plan is a complete bounded selection with explicit unsupported dependencies,
NOT an implemented complete executor for every stored automation. SHA256 checks
integrity, not permission. Replay re-derives intents/reasons from the retained
selection and rejects mismatches even with a recomputed checksum. Tenant-scoped
Read exposes pending/unknown and planning reasons while processing stays disabled;
no owner UI or recovery button is claimed yet.

Real-PG tests cover paired rollback on processing-insert fault, conflicting and
legacy inputs, concurrent exact duplicates, old/new configuration snapshot
consistency, changed-config/unknown-state replay, tenant isolation, cancellation,
capacity including terminal records, bounded selection and explicit unsafe-node
quarantine. No notifier, HTTP/control/context runner or legacy void evaluator is
called. Three local race repetitions and fresh full-server/vet checks pass.

Still open: transactional internal stages, per-effect durable attempt/receipt
records, execution-time authorization/revocation, one-attempt external execution,
visible operational recovery, stable clockless transport identity, all-handler
manual-ACK/session/backpressure/shutdown, application admission receipt/edge
outbox, immutable-image/restore/rollback acceptance and combined server/fresh EXE.
This code does not fix either enabled production durability defect or the
publisher-accepted unsaved transport loss. Existing exact93 guards are unchanged.

### Default-off one-attempt stateless-flow batches (2026-11-14)

The same product package now implements guarded ExecuteOnce for an unblocked
stateless-flow plan, still with NO startup, MQTT/API ingest or scheduler caller.
A reviewed one-attempt Sender adapter is required. Only synthetic isolated test
senders exist; existing production SMTP/Slack adapters are NOT wired or accepted
for this path. In particular their timeout/provider-result behavior is not
silently assumed safe. No notification or device effect was sent during tests.

A serializable claim transaction locks the input, validates retained plan/state,
refuses unsupported stages, compares the complete current configuration against
the retained selection, writes deterministic input+flow history and sets one
attempt UUID/executing state together. No effect happens before that commit.
A failed/uncertain claim commit returns no send permission. History says
processing_started, not notified. There is no retry lease, expiry, takeover or
background requeue. Delays stay tied to durable selection time rather than
starting afresh after each wait. Before each callback a fresh consistent current
configuration check refuses any disabled/changed source, target or policy;
targets are never substituted. This is the authorization check point, not an
atomic transaction across the database and an external provider.

The deliberately conservative policy is ONE ATTEMPT FOR THE WHOLE BATCH. If a
sender error, cancellation or checkpoint failure occurs after claim, the batch
is recorded outcome_unknown when possible. All occurrences are quarantined,
including those never started. A crash leaves executing/attempt evidence with
an explicit no-takeover/no-retry inspection label; it cannot be claimed again.
This policy avoids duplicate external effects by accepting potentially missing
work. It does NOT claim per-effect durable receipts or exactly-once delivery.
Completed means the batch's provider-acceptance callbacks/checkpoint finished,
NOT recipient delivery, actuation or a guarantee every possible flow is supported.

Supported flow history and the final batch checkpoint update transactionally.
If a source is deleted mid-attempt, quarantine can still be recorded even though
its cascading flow history is gone. A failed final completion cannot rearm the
batch. No old evaluator's HTTP/context/control side effects are replayed.
Matched rules/position/history-dependent flows remain planning quarantine until
their own transactional stages exist; they are not bypassed to run the rest.

Local real-PG tests cover durable claim/history before callback, one winning
concurrent claim, refusal of changed policy before/between callbacks, no
retargeting, stopped remaining callbacks after uncertainty, cancellation during
delay, atomic internal failures, final-checkpoint faults and no rearm. Actual
child processes are SIGKILLed after committed claim and after a synthetic provider
receipt; zero/one receipts respectively remain, and neither restart/replay nor
another execution call can resend or take over the attempt. This is isolated
local process proof, not real provider or production transport acceptance.

Final local validation: three real-PG race repetitions of admission+execution,
ten non-race process-kill repetitions, fresh full-server suite and vet pass.
The first full-suite attempt caught a child-fixture lifecycle race (after-claim
helper could exit normally before the parent's kill); the helper now stays alive
and the parent verifies actual stopped process state before SIGKILL. The final
fresh full run passes; the earlier failed run is not accepted evidence. No
product policy or test assertion was weakened. No remote acceptance is inherited.

### Default-off transactional position stage (2026-11-14)

The processing-v1 claim now applies supported position metadata in the SAME
transaction as flow history and its executing/attempt checkpoint. Position-point
configuration is retained at admission and current policy must still match;
there is no cached or substituted point mapping. Per-device row locking retains
monotonic per-axis observation times, the existing two-minute pairing window,
hand-set coordinates until a fresh pair, and no-op handling for invalid/stale
axes. Sampling uses the existing trail distance/heartbeat/retention operation,
now exposed as RecordTrailTx without committing its caller's transaction. The
existing RecordTrail wrapper still owns its own transaction and current runtime
PositionTracker still uses its previous post-commit best-effort trail behavior;
this default-off stage does NOT silently fix the enabled production path.

A trail failure or attempt-state failure rolls back the axis, published position,
trail, internal history and claim together. A committed claim that is then
interrupted retains the position and the unclaimable attempt; there is no second
metadata or external attempt. Concurrent axes serialize on the same device row;
an unstarted serialization loser remains pending, not implicitly completed.
Unsupported rules/history/side-effect nodes still quarantine the entire plan
BEFORE any position change. No geofence evaluation or notification is added here.

Three local real-PG race repetitions cover pair/stale/equal-time/invalid axes,
wide pair windows, source revocation, retained manual coordinates, trail/state
fault rollback, concurrent axes and caller rollback. The stage remains default
off with no API/MQTT/startup caller. Rule/history stages, real sender adapters,
operational UI, transport/receipt and deployment acceptance gates remain open.


### Read-only retained processing evidence view (local, 2026-11-15)

System health has a collapsed **Staged processing evidence (read only)** panel.
An interactive workspace admin can inspect one exact event ID and original
RFC3339 observation timestamp. Opening the panel, loading the page, or editing
identity does not fetch evidence; only the explicit Inspect button makes a GET.
The API refuses API keys, customer-scoped admins and non-admin roles. The query
is tenant-scoped, bounded to one exact identity and five seconds, sends no-store,
and never applies a schema, claims work, repairs state or invokes execution.
An absent staged table is reported as absent, not installed on demand. Missing
records do not prove the input was never received or processed; failed or invalid
integrity checks remain unknown, with no automatic retry.

The response validates the retained canonical envelope/plan/state using the same
read path as processing-v1. It returns identity, policy/selection time, state,
attempt ID, counts and planning/attempt quarantine reasons only. Destinations,
message bodies, definitions and raw plans are omitted. Pending is not execution;
executing and outcome_unknown prohibit takeover/resend; completed means batch
callbacks/checkpoint finished, not recipient delivery or device actuation.
Editing identity clears stale evidence. A failed refresh also clears it, and a
slow older response cannot refill another identity. Microseconds are compared,
not silently rounded to browser milliseconds.

Local isolated PostgreSQL/race tests cover absent staged schema, tenant/role/key/
customer boundaries, exact identity validation, real immutable admission and
unsupported-history quarantine, response redaction, state inspection and bad
plan-digest refusal. State-display cases are synthetic retained SQL fixtures;
they do not assert an actual provider sent anything. Chromium at1440/390 tests
pending/unknown/completed labels, five explicit read-only checks and no writes,
microsecond-mismatch refusal, cleared evidence after failure, no page overflow
or browser errors; those browser responses are synthetic API fixtures.

This is an inspection control, not operational recovery or a working enabled
production processing pipeline. There is no Activate, Retry, Resume, Send or
Take over button. Current MQTT/HTTP/legacy evaluators and exact93 Update guards
remain unchanged. Production ACK/derived-replay defects, broker durability,
real sender adapters, admission receipt/edge outbox, immutable-image restore/
rollback and owner-update acceptance remain open. Inspect the exact published
commit's full CI before treating local tests as remote acceptance.

### Default-off one-attempt Slack adapter (local, 2026-11-15)

The staged processing package has a separate explicit-credential Slack sender,
with NO environment lookup, startup/MQTT/API worker wiring or change to the old
production notifier. Its constructor fixes the official HTTPS chat.postMessage
endpoint, normal certificate/hostname verification, TLS1.2 minimum, no inherited
proxy, bounded dial/header/body/total time, no redirects, no reusable connections
or retry path. Exact C/G/D conversation IDs only: names and U user IDs that might
open a DM are refused. Text is nonempty valid UTF8, at most4000 characters; explicit
mention/channel markup is refused and automatic expansion/markup/link/media
unfurls are disabled. No identity override, alternate recipient or remote lookup.

HTTP200 alone is not acceptance. The complete response is at most64KiB, valid
JSON without duplicate or case-colliding keys, bounded nesting, literal ok=true,
exact retained channel and a valid message timestamp, with no truncation/warning.
Refusal, rate limit, timeout, partial response, redirect or lost response returns
a generic unknown result without provider body, token or automatic retry. Through
ExecuteOnce, the whole claimed batch becomes outcome_unknown and cannot be
rearmed, including remaining occurrences not attempted. A changed channel policy
between two requests prevents the second request. Completed is provider response
acceptance only, not recipient delivery. No per-effect durable receipt is added.

Current Slack semantics checked against its method documentation:
https://docs.slack.dev/reference/methods/chat.postMessage/ . Tests use only local
synthetic TLS HTTP servers and synthetic credentials, plus isolated PostgreSQL
for actual claim/history/attempt/no-rearm checks. They cover success, false/missing
ok, wrong channel, missing timestamp, warnings, duplicates/case collisions,
oversize/deep/trailing JSON, redirects, dropped response, rate limits, cancellation,
body/header timeout, invalid audiences/text and untrusted TLS. Three local PG race
repetitions and a fresh isolated-database full server suite/vet pass. An initial
full run on reused development PostgreSQL hit retained fixture-ID conflicts and
is not acceptance evidence; the final fresh-database run passed. No real Slack credential/channel, actual provider acceptance,
SMTP support, production activation or delivery claim follows from these tests.
Enabled production ACK/derived-replay defects and transport/deployment acceptance
remain open; exact93 Update behavior is unchanged.

### Default-off mandatory-TLS SMTP adapter (local, 2026-11-15)

The same staged package has an explicit SMTP sender; no production notifier or
startup/transport worker is changed. The constructor requires either implicit
TLS or STARTTLS with normal certificate/hostname verification, TLS1.2 minimum
and an explicit host/port/sender. There is no plaintext fallback, insecure TLS
option, environment lookup, MX discovery or automatic resend. Optional PLAIN
credentials are used only after verified TLS and advertised AUTH PLAIN support;
explicit empty credentials select a TLS relay without AUTH. Invalid or partial
credentials/configuration are refused rather than silently downgraded.

Each occurrence opens one connection with bounded dial and total context/socket
deadlines, closes on cancellation and caps total inbound SMTP/TLS bytes64KiB to
bound multiline replies. It sends one exact ASCII mailbox recipient, one fixed
sender and one DATA transaction. Valid bounded UTF8 text is quoted-printable MIME
under constant headers, without HTML, attachments, CC/BCC or recipient lookup.
A final DATA acknowledgement establishes relay acceptance only. Lost/failing final
responses quarantine the whole batch, including unstarted occurrences; no retry,
RSET/resubmit or recovery send follows. Successful DATA is not turned unknown
because of a later QUIT failure: the connection is simply closed. No recipient
delivery, durable per-effect receipt, mail queue or production activation claim.

Synthetic local TLS SMTP fixtures plus isolated PostgreSQL cover implicit TLS and
STARTTLS, exact MIME/body/recipient, optional explicit no-AUTH relay, missing TLS
or AUTH extensions, wrong hostname/untrusted CA, injection/list/display-name input
refusal, auth/MAIL/RCPT/DATA/final refusal, oversized greeting, canceled/stalled
connections, lost final receipt, actual committed claim/history before DATA and
revoked-between-occurrences refusal. Uncertain attempts cannot rearm. Three local
real-PG race repetitions, final fresh-database full server suite and separate vet
pass. An initial fixture did not handle SMTP auth cancel;
that fixture was corrected. The first extension-negative test also caught missing
explicit AUTH capability validation; the product now refuses before sending AUTH.
Neither failed test run is acceptance evidence. No real email/provider/credential
was used. Standard library protocol semantics checked at https://pkg.go.dev/net/smtp .
Production ACK/replay defects, admission/outbox, staged94 image/restore/rollback,
real-provider acceptance and combined server/EXE deployment gates remain open.

### Default-off mixed SMTP/Slack batches and preflight (local, 2026-11-15)

NewNotificationSender joins the separate staged SMTP and Slack adapters under
explicit copied configuration, with no environment lookup or provider call in
the constructor. Only the configured email/Slack capabilities are available;
unknown types, missing adapters and invalid targets/text are refused. The
complete retained intent list is preflighted inside the claim transaction BEFORE
position metadata, flow history or attempt state can change. This pure check
makes no network calls and does not prove credentials, authorization or delivery.
Direct built-in SMTP-only/Slack-only senders perform the same full-plan check;
a mixed batch cannot partially send before discovering an unsupported later
occurrence. Package-private preflight cannot be implemented by external packages.
The engine still permits separately reviewed synthetic/test Sender implementations.

The existing authorization check still runs after preflight and immediately
before each callback. Dispatch preserves exact retained order and targets, never
substitutes a channel, and uses the same one-attempt whole-batch quarantine:
uncertain SMTP/Slack responses or a policy change stop all remaining occurrences,
including those not started. Neither a new sender nor duplicate input can rearm
an executing/unknown/completed attempt. There is no automatic retry, fallback to
a different provider, per-effect receipt, worker, API/startup wiring or activation.
Enabled production ingest/legacy notifier/exact93 guards remain unchanged.

Isolated PostgreSQL with actual local TLS SMTP+HTTPS fixtures exercises
email -> Slack -> email order, position/history/claim committed before first
network operation, mixed success, SMTP lost final receipt, Slack refusal and
revocation after either provider. Missing/typed-nil adapters and invalid later
recipients fail while input stays pending, without position/history/attempt or
network changes; repeated refusals release the transaction/row lock. Constructors
copy configuration and do not dial; unknown channel types and leaked input detail
are refused. Three real-PG race repetitions, fresh full-server suite (four package
workers) and vet pass. An initial unbounded-package-concurrency full command hit
the execution time budget and was not accepted; the final fresh run exited0.
These are synthetic protocol
endpoints, not real-provider acceptance, delivery or enabled-pipeline durability.
Full transport admission/ACK/outbox, rules/history stages, per-effect evidence,
immutable staged94 images/restore/rollback, GUI click/UAC/reboot/physical meter
and the joint secure-server/fresh-EXE handoff remain open.

### Default-off strict MQTT telemetry admission boundary (local, 2026-11-15)

Engine.AdmitMQTT binds the existing transactional processing-v1 admission to a
bounded exact telemetry wire envelope and topic identity. The caller MUST already
have authenticated the publisher and enforced broker ACLs; parsing a topic string
is not authentication. No production handler, startup or ACK mode calls this
method. Existing enabled MQTT acknowledgement/replay defects are NOT fixed.

The boundary rejects unknown/case-folded/duplicate JSON keys, null or missing
required fields (including value), invalid UTF8, oversized payloads, wildcard or
malformed topic identities and payload/topic tenant/gateway disagreement. Topic
identities may be omitted from the body but cannot be substituted. It requires an
original stable publisher timestamp exactly representable in microseconds, with
NO receive-time fallback or silent rounding. Current sources emitting arbitrary
nanoseconds/clockless readings need a separately reviewed stable wire identity;
this boundary does not pretend they are compatible or change their output.

A receipt is returned only after the existing Admit commits or reconciles an
identical retained input. It contains exact event/time, retained state and new vs
replay only, no plan/targets/message text. Pending/unknown/executing/completed
remain distinct and do not authorize execution, rearm, MQTT PUBACK or an edge
application receipt. Admission makes no derived or external call. Database/commit
errors return a zero receipt, including uncertain outcomes; explicit exact-input
reconciliation is distinct from automatic external-effect retries. Replays return
the original plan/state even after configuration changes or terminal attempt state.

Isolated PostgreSQL tests cover commit/insert refusal with zero receipt and paired
rollback, legacy/no-journal input, identity conflict, foreign topic, cancellation,
absent staged schema, strict wire rejection, concurrent exact admissions and
explicit loser reconciliation. Three race repetitions, a fresh full-server suite
(four package workers) and vet pass. An initial legacy
fixture omitted telemetry's required unit and was corrected; only final passes
are accepted. No broker/session/manual ACK, all-handler/backpressure/shutdown,
edge outbox, actual publisher retransmit or power-loss durability is claimed.
Production activation, staged94 immutable-image/restore/rollback, rules/history
stages, per-effect evidence and joint server/fresh-EXE readiness remain open.

### Isolated MQTT admission gate (default-off, no subscriber wiring)

`NewMQTTGate` now constructs an explicitly enabled Engine's bounded synchronous
adapter with 1-64 admitted handlers. Zero/nil gates refuse. It accepts only
non-retained QoS1 messages, copies the bounded payload and invokes that message's
`Ack` only after `AdmitMQTT` returns committed or exact-replay evidence. Failed
insert/commit, missing schema, malformed/foreign input, legacy/conflicting input,
cancellation and capacity/closed refusal return zero evidence without ACK.
Each duplicate delivery may need its own protocol ACK; no derived work is run.
ACK invocation is not proof of broker receipt, edge application acceptance or
provider delivery. An interrupted ACK is uncertain; exact-input reconciliation
retains one admission without rerunning effects.

Capacity refusal is immediate, with no internal queue, worker or retry. Close
permanently refuses new calls and waits for admitted handlers including ACK to
return. A timed-out Close leaves the gate closed and may be called again to wait;
it does not cancel in-flight transactions or prove rollback. Caller-owned
contexts bound their work. Real isolated PostgreSQL tests observe an admission
blocked on the actual advisory lock, refusal at capacity before commit, canceled
rollback with no ACK, and drain during a blocked ACK after commit. They also cover
concurrent Close calls, timeout remaining closed, ACK panic releasing capacity,
commit-visible independent reads during ACK, exact replay and the refusal matrix.
Three race repetitions and a fresh full-server suite/vet are the local gates.

This is NOT an all-handler/manual-ACK production fix. No production subscriber
constructs the gate, changes AutoAck/session mode or switches telemetry. Its caller
still must establish authenticated topic ACLs, manual ACK, stable persistent
sessions, all-handler failure/shutdown behavior and broker/publisher durability.
Returning a refused-message error alone does not make Paho redeliver it. No real
broker/PUBACK recovery, source retransmit/outbox, GUI/native installer, hardware,
provider delivery, owner activation or staged94 image/restore acceptance is
claimed by these adapter tests. Existing runtime ACK/replay and unsaved broker
input-loss findings stay open. Existing exact93 update guards remain unchanged.

The first remote gate successor `de0f568` normal CI43738528642 was RED in
`TestReportGateWaitsThenGetsSlotAndHonoursCancel`. Other jobs passed, but later
Go edge/mTLS steps were skipped and that tip is not accepted. Investigation found
an existing test reading the report gate's tenant map while the release goroutine
could still be undoing accounting after freeing its global slot. The failure said
"leak after cancel: map[]". The test now joins the full release and inspects the
map under its mutex; no report-gate production behavior or capacity was changed.
One hundred local race repetitions pass. A replacement needs its own full-server
and remote exact-head acceptance; the red run is not reclassified as passing.

### Staged gate live-broker subprocess acceptance (test-only)

The actual `MQTTGate` now has an opt-in isolated PostgreSQL and live Mosquitto
subprocess test, also reached by the existing local mTLS pipeline suite as the
separately named `StagedPlaintextProcessingGate` subtest. That name matters: this
fixture uses anonymous PLAINTEXT LOOPBACK only, a stable subscriber ID, manual ACK
and a live in-memory broker. It does not extend the pipeline's TLS/ACL proof to
staged processing, and creates no production subscriber, activation option or
all-handler configuration.

An existing packet observer records subscriber deliveries and actual forwarded
PUBACK packets. A synthetic database insert refusal produces neither retained
telemetry/work pair nor observed PUBACK. Killing and restarting that test
subscriber with the same persistent session redelivers and retains one pending
pair. A second input stops inside an ACK wrapper after the real gate commits but
before Paho Ack; SIGKILL and restart reconcile the same pair without duplicate
admission. A synthetic retained `outcome_unknown`/attempt ID and the ENTIRE
captured plan survive that replay even after a notification target changes.
An ordered unique publisher barrier confirms resumed delivery; no derived-flow
history is created. There are no provider sends or credentials.

Three local race repetitions pass. Initial harness failures used the base URL
instead of the child database (a connection config's original ConnString was not
rewritten), and queried a nonexistent flow_runs tenant column; the fixture now
passes the explicit isolated database URL and joins through flows. Only final
passes count. This is subscriber-process/live-broker recovery evidence, NOT broker
restart, unsaved broker input recovery, disk/fsync/power-loss, edge publisher
outbox/application receipt, production ACK/session policy, real provider or owner
readiness. Existing open runtime/unsaved-input findings and exact93 update guards
remain unchanged. The normal exact-head suite still must pass before acceptance.

### Staged gate direct certificate-required transport (test-only)

`StagedCertificateProcessingGate` adds a SEPARATE disposable mTLS broker variant
of the actual staged Engine/MQTTGate subscriber subprocess test. Broker config
requires certificates and certificate-CN usernames, uses generated `brokeracl`
entries, and the gateway/subscriber use production `mqttconfig.Options` to verify
the local server certificate. A missing-client-certificate handshake is actually
refused. The test-only ingest subscriber reads `t/#` under its service identity;
a gateway's foreign-topic publish has zero callback/admission before an ordered
authorized same-publisher telemetry barrier. The broad subscription makes that
ACL assertion meaningful rather than merely failing to subscribe to the target.

The direct TLS variant also exercises DB refusal, subscriber SIGKILL/restart,
commit-before-ACK interruption, one-pair exact replay with complete retained
plan/unknown attempt unchanged despite target edits, and zero derived history.
It connects directly, not through a TLS-terminating observer. Its callback and
ACK-invocation markers are NOT encrypted wire PUBACK evidence. Actual forwarded
wire PUBACK observation remains the separate plaintext variant's bounded proof.
Three local race repetitions of BOTH variants pass. The initial test helper
passed `1` instead of transport `true` for TLS; fixed before final passes.

These are synthetic certificates/loopback services and test-only subscriber
options, not a production processing startup mode, identity permission grant or
all-handler ACK/session policy. No broker restart/disk/fsync/power-loss,
unsaved-input recovery, publisher outbox/application receipt, provider delivery,
GUI/native installer/hardware or owner readiness is accepted. Runtime ACK/replay
and candidate unsaved broker-input findings, exact93 guards and staged94 image/
restore gates remain unchanged. A new remote exact-head suite must pass too.

### Receipt identity binding groundwork (default-off, in-process only)

The staged `AdmissionReceipt` now includes version1, policy `processing-v1`,
tenant/gateway/device/point/event IDs, original UTC microsecond observation time,
lowercase SHA256 of the ORIGINAL canonical envelope, retained state and new/replay
flag. The digest hashes canonical Envelope JSON in its declared field order,
including default optional fields, not raw MQTT bytes. A literal protocol vector
pins that representation; whitespace/key order, omitted topic identities and
same-instant offset timestamps normalize to the same digest. A changed canonical
input field produces a different digest. A future incompatible canonical encoding
needs a version decision rather than silently changing this representation.

Receipt construction uses the original retained envelope after real transaction
commit or exact replay, never mutable configuration/targets or unchecked wire
bytes. It refuses unexpected policy/state or noncanonical time and returns zero
on any admission error/conflict. State changes do not change input identity/digest
or authorize replaying effects. Complete route/identity/digest binding is a
prerequisite for a future edge outbox, not an implemented deletion protocol.

Three local PostgreSQL race repetitions cover receipt vectors, wire/gate refusal,
commit/replay, complete identity/digest binding, terminal retained states, changed
targets and conflict-zero receipt, plus no plan/target/message/attempt disclosure
or derived history. The local development checkout and services were restored
from the exact published review tip after an environment reset before this work;
no owner environment was restored or changed. Fresh full-server/vet and a new
remote exact-head run remain the acceptance gates.

NO receipt is published, no MQTT topic/ACL/permission is added, and no edge queue
item is matched or deleted. A digest is not a MAC/signature, source authentication
or evidence of MQTT/provider delivery. A future authenticated receipt receiver
must match the complete version/policy/route/identity/time/digest and establish its
sender before deleting anything. Existing broker-ACK-based queue behavior is
unchanged and is not called application admission. Production transport/all-handler
ACK/session, broker-disk/unsaved-input recovery, outbox, provider, native/hardware,
staged94 image/restore and owner-readiness gates remain open. Exact93 guards remain.

### Separate staged edge admission outbox foundation (unwired)

`edge/internal/admissionoutbox` is a new opt-in library, NOT the production
`queue.Queue` and not an owner migration. Disabled Open refuses before touching
its path. Enabled isolated tests use a separate absolute-path SQLite database,
WAL/FULL, a pinned schema/version/policy and persisted capacity. Legacy queue
schemas, altered schema/trigger/policy/version and capacity changes are refused,
not migrated. No existing queue code, publisher or runtime startup calls it.

Put retains caller-created stable event/time and complete canonical reading
before returning positive evidence. It refuses missing clocks, non-UTC or
submicrosecond time, non-finite values and invalid routes rather than inventing
an observation time or silently rounding identity. Its literal canonical JSON
vector matches the separately pinned server receipt vector. Exact duplicates
return the original sequence even at capacity; conflicting payload/route at the
same event/time is refused. A full store refuses the new input with no oldest-row
eviction. Failures and uncertain commits return zero evidence. Callers must
visibly surface failed retention; no runtime acquisition path does so yet.

Next returns an ordered bounded batch only after rechecking every stored row's
identity/time/topic/canonical payload/digest. Any bad row refuses the whole batch,
not silent loss. Pure typed MatchReceipt compares version/policy/full route/event/
time/digest/state, but is deliberately NON-DESTRUCTIVE. It is not a network JSON
receiver or source authentication. A forged receipt with the same public fields
can match, so there is NO deletion, delivered marker or acknowledgment API.
Neither broker PUBACK nor completed state changes storage. Authenticated receipt
transport and a reviewed atomic deletion/reconciliation protocol remain required.

Local tests cover disabled/no-path access, legacy database preservation, schema
refusal, canonical vector and invalid inputs, duplicate/conflict/capacity/reopen,
WAL/FULL settings, all receipt binding mutations, terminal-state non-deletion,
whole-batch corruption refusal, cancelled/closed operations, concurrent handles
never overfilling, and actual child-process SIGKILL after committed Put followed
by reopen/exact replay. That is process-restart evidence, NOT disk power-loss,
filesystem/hardware, broker/publisher transport, physical meter or owner proof.
Full edge/server and a new exact-head remote suite remain the publication gates.
The initial cold-cache local full-server command exceeded its time budget and is
NOT accepted; the fresh isolated final database run is the accepted local suite.
No topic/ACL/permission, worker/retry, provider effect, native installer, exact93
update behavior, owner activation or deployment changes are included. All-handler
manual ACK/persistent sessions, authenticated application receipt, runtime edge
outbox wiring and capacity UX, immutable staged94 restore/rollback and the joint
secure-server/fresh Windows installer acceptance remain open.

### Signed admission and exact staged reconciliation (unwired, opt-in only)

This next isolated path adds to the non-destructive foundation above. It does
NOT activate a publisher/receiver, migrate an owner database or change the
existing production broker-ACK queue. No startup handler uses either new API.

Engine.AdmitSignedMQTT requires BOTH the existing explicit enabled engine and
explicit enabled signing configuration. Bad audience/key/config refuses before
DB access. It signs only the existing committed/exact-replay AdmissionReceipt,
not arbitrary caller-provided receipt data, and returns no token on admission
failure/conflict or observed cancellation. Caller-authenticated publisher/topic
ACLs are still prerequisites. It does not publish or execute derived work.

The version1 signed wrapper uses Ed25519, a domain-separation prefix, SHA256
public-key identifier, exact deployment audience and the complete existing
receipt. Canonical JSON bytes are signed. Edge verification requires an explicitly
pinned public key, exact audience and tenant/gateway scope, not a key supplied
by the message or auto-discovered from the server. Exact re-encoding rejects
alternate/duplicate/unknown/case-folded keys, malformed/trailing/oversized input
and noncanonical encoding. Cryptographic validity alone never grants trust.
Ephemeral isolated tests generate keys; no runtime keys, token, permission,
enrollment, storage, rotation, revocation or trust/rollback policy is provisioned.
Those production pairing and key-management decisions remain acceptance gates.

Store.ReconcileSigned is a separate explicit opt-in staged API. It verifies the
signature/scope, rereads the caller-selected sequence inside a SQLite transaction,
checks full original route/event/time/canonical payload/digest against the signed
receipt, then deletes only that exact row and commits. Failed verification,
foreign/changed input, corrupt retained evidence, cancellation and failed DELETE
return false without positive deletion evidence. A commit error is uncertain,
not proof of rollback. Reconciliation must inspect the SAME stable identity;
never create a fresh event or retry external effects. Missing already-deleted
rows return ErrMissing, not a second positive acknowledgment. Existing pure
MatchReceipt remains non-destructive. Broker PUBACK/unsigned receipts cannot
invoke a trusted deletion path. Terminal receipt states mean retained admission
only, never notification execution, provider delivery or recipient read.

Isolated tests exercise an actual server PostgreSQL admission/signature whose
public evidence is passed to an independent edge Go test, retained in its staged
SQLite outbox, verified and atomically deleted. The bridge contains only a
synthetic reading, public key and signed evidence, never the ephemeral private
key. It also covers failed admission/conflict producing no token, replay after
configuration/state changes, all trust/binding mutations, wrong key/domain,
properly signed but noncanonical/foreign evidence, duplicate/unknown/trailing
encodings, failed DELETE rollback, corrupted retained row, cancelled operation,
concurrent reconciliation with one positive result, exact missing-row handling,
and actual child SIGKILL after committed deletion followed by reopen. These are
in-process/cross-module and process-restart tests, NOT network receipt delivery,
disk power-loss or owner/hardware evidence. The first local compile attempt
caught a test import/helper name collision; it was fixed before passing tests.

No network endpoint, receipt MQTT topic/subscription/ACL, signer key provisioning,
publisher retry policy or runtime edge reconciliation caller is added. Full fresh
server/edge/vet and exact-head remote tests remain required before accepting this
slice. All-handler manual ACK/session/shutdown, authenticated runtime pairing and
transport/key lifecycle, capacity UX, derived stages/per-effect receipts,
staged94 immutable-image restore/rollback and the joint secure-server/fresh
Windows installer/hardware acceptance remain open. Exact93 guards are unchanged.

### Bounded staged publisher adapter (unwired, no transport implementation)

The explicit opt-in admissionoutbox.Publisher now connects the separate retained
input store, a one-call Exchange contract, pinned receipt verification and atomic
reconciliation. It is NOT a daemon or runtime switch. No production caller or
network Exchange implementation exists; mqttc.Publish/PUBACK alone cannot satisfy
its requirement for signed SERVER ADMISSION evidence.

RunOnce snapshots at most1-256 rows, revalidates the whole batch and preflights
its complete tenant/gateway scope before the FIRST send. It invokes Exchange
sequentially at most once per selected row, using a copied payload and frozen
trust pin. Errors, missing/bad receipts, observed cancellation or uncertain local
commit stop the batch before the next row. Only successfully pinned, fully bound
signed evidence permits the existing exact-row transactional deletion. Selected,
Attempted, Reconciled and StoppedSequence report partial progress without calling
remaining snapshot size a live queue depth. Reconciled means admission ONLY,
never derived effects/provider delivery.

There is no internal retry, reconnect, redirect, identity/time substitution,
parallel send or automatic next batch. A caller must explicitly invoke a later
SAME-input reconciliation after an uncertain result. Close permanently refuses
new batches and waits for the current batch including reconciliation; timeout
stays closed, not proof of cancellation or rollback. Panic releases the local
batch gate but does not convert uncertainty into success. Exchange must honor
context and perform exactly one operation without retries/fanout. That contract
is not a tested network implementation. Dedicated store/Exchange ownership is
required during a run; the gate protects this instance only, NOT other processes
or publisher instances. Cross-process ownership/lease and crash-mid-network
coordination remain runtime acceptance gates.

Isolated tests cover disabled/invalid/typed-nil config, frozen trust pin,
whole-batch scope/corruption refusal before any send, empty batches, batch bounds,
partial success then failure without sending a third row, broker-only ACK,
unsigned/wrong/tampered receipts, send error/cancel/panic retention, concurrent
invocation refusal, Close timeout/drain, transport payload mutation isolation,
store reopen retaining the exact same sequence/payload and later explicit signed
reconciliation. The existing real PostgreSQL server-to-independent-edge fixture
now also supplies actual committed and terminal-replay signed evidence through
this publisher contract: a synthetic first exchange loses the response, retains
the input, and a second EXPLICIT call reconciles the same input. No network
exchange occurs in that fixture. Both verbose bridge markers are local evidence;
normal full-package CI does not separately print passing subtest logs. Initial
local frozen-pin test failure was a signing-fixture key-ID mutation, fixed before
passing repetitions. No production key provisioning, transport/topic/ACL,
publisher worker, original queue switch, owner migration, native installer or
exact93 behavior change is included. Full fresh server/edge/vet and a new exact-
head remote suite remain the acceptance gates. Runtime authenticated pairing/key
lifecycle, one-attempt network transport, all-handler persistent ACK/session,
capacity UX, derived stages/per-effect receipts, staged94 images/restore and the
joint secure-server/fresh Windows installer/hardware outcome remain OPEN.

### Explicit one-attempt HTTPS Exchange (unwired, loopback mTLS tests)

The separate admissionoutbox.HTTPSExchange now implements the staged Exchange
contract behind explicit enabled configuration. It requires exact HTTPS endpoint
without URL credentials/query/fragment, supplied trust roots, matching client
certificate/private key and a1-30second whole-operation timeout. The roots and
certificate bytes are detached from caller configuration; private-key objects
must not be mutated concurrently. TLS validates the endpoint hostname and CA;
the server must request/verify the client certificate. No runtime caller, endpoint
registration, key enrollment/provisioning, owner setting or production queue
switch is added. TLS is NOT a replacement for the independent signed receipt pin.

AdmitOnce preflights the full canonical retained item before network access,
sends one HTTP/1.1 POST with the exact retained payload and derived topic header,
and uses a fresh connection/Transport per invocation. POST has no GetBody or
idempotency header, redirects are refused, environment proxies are ignored,
keepalive/HTTP2 are disabled, and there is no application retry or automatic next
request. Standard DNS/TCP address selection remains the normal dialer, not a claim
of one IP lookup or TCP packet. Request/response header/body/whole-operation
bounds apply; non200, nonJSON, encoded, truncated, empty or over8192byte responses
fail without positive evidence. Automatic compression is disabled. Any error can
follow a real server commit and MUST retain the SAME input for explicit later
reconciliation. Returned bytes still require the existing pinned signature/full
identity/atomic deletion path; a successful TLS/HTTP response alone cannot delete.

Disposable loopback tests cover client-certificate-required handshake, wrong CA,
wrong hostname SAN and absent client certificate refusal before any HTTP handler,
exact topic/body/HTTP1.1/close semantics, inherited bad proxies not used, no redirect
or503retry, empty/oversize/encoded/nonJSON/unsigned/truncated responses, abrupt
response loss, cancellation, preflight refusal before network and bounded timeout.
The real PostgreSQL server-to-independent-edge fixture additionally forwards
ACTUAL committed and terminal-replay server signatures through this mTLS network
leg: the first handler abruptly loses the response, exactly one POST occurs and
the row remains; a second EXPLICIT publisher invocation sends the same input,
verifies the actual replay evidence and atomically deletes it. Its HTTP handler
only forwards precomputed PostgreSQL-backed evidence, not live transactional
admission at request time. It is NOT a production authenticated admission handler,
server authorization/pairing or end-to-end owner integration. Local verbose marker
SERVER_SIGNED_MTLS_EXPLICIT_REPLAY_OK is separate from normal package-CI output.

The first cold-cache transport-test command exceeded its time budget and is NOT
accepted. A bounded verbose run and final repetitions are the accepted tests;
fixture cancellation cleanup was bounded and wrong-host certificate installed
before listener start. Full fresh server/edge/vet and exact-head remote acceptance
remain required. Runtime server handler/client identity authorization, deployment
endpoint/key lifecycle, cross-process publisher ownership, all-handler ACK/session,
capacity UX, derived stages/per-effect receipts, staged94 images/restore and joint
secure-server/fresh Windows installer/hardware acceptance remain OPEN. Exact93,
production queue and owner state are unchanged; no new token/permission or physical
write is included.

### Certificate-bound real admission HTTP handler (unwired)

`ingestprocessing.AdmissionHTTP` is an explicitly constructed, default-off
handler, not a registered API route, listener or owner deployment. It freezes
an explicit administrator-supplied full leaf-certificate SHA256 -> exact
telemetry topic map (1-256 entries, no duplicate certificates), a signing key
copy and deployment audience. It requires actual request TLS handshake evidence
with a verified chain matching the peer leaf, then checks the exact certificate
pin, topic header and payload route before invoking the real transactional
`AdmitSignedMQTT`. Common names and proxy authentication headers grant nothing.
This is a static isolated binding, NOT pairing, revocation, key enrollment or
rotation. A future dedicated server must require verified client certificates,
protect keys and configure header/idle timeouts and header size limits. Do not
mount behind TLS termination or treat a proxy header as request TLS evidence.

The handler accepts only HTTP/1.1 POST at the fixed staged path, with no query or
encoded alternate path, exactly one JSON content type and exact topic header,
no content encoding and at most 8192 input bytes. It sets actual connection
read/write deadlines (1-30 seconds) and a transaction deadline; wrappers without
deadline support refuse. It returns only the actual committed/exact-replay
signed receipt, with no-store/connection-close. Any database, deadline, short
write or connection-loss outcome is uncertain, not rollback. No retry, derived
execution, provider send, MQTT ACK or existing production queue change occurs.

New isolated acceptance invokes this actual handler over disposable loopback
mTLS, real PostgreSQL admission and the independent edge retained store,
HTTPSExchange, Publisher, pinned signature verification and atomic deletion.
The first response is dropped AFTER real handler admission/signing. Edge keeps
the exact row. Only a second explicit RunOnce sends the SAME input; actual
request-time replay signs the original committed plan and edge deletes only
after verification. The server asserts exactly two requests, one telemetry and
processing row and zero started effects. Unlike the earlier forwarding fixture,
this test does NOT forward precomputed receipt bytes. Marker:
`LIVE_HANDLER_PG_MTLS_EDGE_REPLAY_OK`. A conflicting input gets no signature.
Other tests cover invalid configuration, copied key/routes, foreign same-CA
client, absent client certificate, unverified/mismatched chain, proxy spoof,
foreign or duplicate topic, malformed/cross-tenant/oversized body, duplicate
content type and unsupported method/path/query/encoding before database access.
Actual connection-deadline tests refuse a slow incomplete body; unsupported
deadline wrappers fail closed. A PostgreSQL insert trigger refusal yields no
signature and neither telemetry nor processing row for that new input.

This is still isolated handler acceptance, not an enabled production service or
end-to-end owner readiness. Runtime listener/pairing/key lifecycle and dynamic
revocation, cross-process publisher ownership, capacity UX, all-handler
ACK/session/shutdown, derived work replay, staged image/restore compatibility,
GUI/UAC/reboot/physical meter checks and combined server/fresh EXE handoff remain
open. Existing exact93 update guards and native evidence scope are unchanged.

### Explicit publisher ownership across cooperating local processes

The unwired Publisher now acquires a dedicated adjacent SQLite ownership guard
before taking its input snapshot or invoking Exchange. `BEGIN IMMEDIATE` with
zero busy timeout stays held through the entire explicit batch, including a
blocked exchange and signed reconciliation. Another instance/process refuses
before Exchange instead of waiting to perform a later send. Cancellation or a
Close timeout cannot release a still-running exchange's ownership. Release runs
with its own bounded context after the batch returns. Release failure is reported
as uncertainty, never converted into permission to send again.

The guard file is `<canonical-input-path>.publisher-owner.sqlite`, with an exact
versioned single-table schema. Existing foreign/altered/extra-row/empty-row guard
schemas refuse, not migrate or replace. It is separate from the retained input
database, so collecting new retained rows does not wait on a network request.
The input schema/capacity/policy and production queue remain unchanged. The
in-process Publisher gate and permanent Close/drain semantics still apply.
Existing path and parent symlinks are canonicalized so those aliases converge.
The guard itself must be a regular file, not a symlink or special file.

This is coordination between cooperating processes using the SAME canonical
local input database. Both files must remain in a trusted local directory. Do
not hardlink, rename, copy, replace, delete or independently restore either while
publishing. Network filesystems, hostile local directory mutation, hardlink
aliases, independent copies and distributed ownership are NOT covered. The
guard does not authenticate a process, confer tenant authority or stop arbitrary
code that bypasses Publisher and calls Exchange directly. Runtime packaging
must preserve this single-path/private-directory contract and still coordinate
collection, pairing, source changes and lifecycle. No startup uses it yet.

Five local race repetitions cover two Store/Publisher instances, refusal before
send, input collection during a blocked exchange, Close timeout retaining the
guard, explicit later same-input reconciliation, canonical parent aliases and
malformed/symlink/cancel refusal. An actual child process holds ownership inside
Exchange while its parent is refused. The child is killed, its original retained
payload is checked, and only a later explicit parent RunOnce reconciles it.
Marker: `PUBLISHER_PROCESS_KILL_OWNER_RELEASE_SAME_INPUT_OK`. There is no PID-file
lease, clock expiry, timed takeover or automatic restart/resend. Process death
releases OS-managed SQLite locks; it does NOT roll back a remote admission,
remove the retained row or prove power-loss/physical-disk durability. The process
test is local Linux execution, not Windows native or network-filesystem proof.

Enabled runtime/pairing/key lifecycle, capacity UX, all-handler ACK/session,
derived work replay, staged image/restore compatibility, GUI/UAC/reboot/physical
meter checks and the combined secure-server/fresh EXE handoff remain open.

### Explicit scoped edge admission session (unwired composition)

`admissionoutbox.Session` now joins the retained Store, real HTTPSExchange,
pinned Publisher, local ownership guard and permanent Close/drain lifecycle.
OpenSession requires explicit outer AND component opt-ins, stable tenant/gateway
scope, deployment receipt pin/audience, TLS roots/client certificate, exact
endpoint and bounded batch configuration. Invalid transport/trust configuration
refuses before opening a file. No startup/collector/GUI route opens it yet; this
is not pairing, enrollment, a trust grant or an owner enable switch.

Retain accepts only the configured tenant/gateway, retains the caller's SAME
stable canonical event/time and returns committed evidence or explicit failure.
It never sends. SendOnce performs only the existing explicit bounded batch and
never schedules another one. Status exposes current session open/closing/closed,
its own send-in-progress flag, instantaneous retained/capacity/available/full
counts and a COPY of the last explicit batch result/outcome. Full refuses NEW
input without eviction; exact retained duplicates can still succeed. Count is
not a corruption/receipt health check, provider delivery estimate or promise of
space after the snapshot. No payload, endpoint, key or filesystem path is in the
status shape. Another process's active send is not this session's sending flag.

LastSend is process-local and absent after reopening, not a durable audit log.
Its outcomes distinguish idle, admission-confirmed, refused before an attempt,
and uncertain after an attempt. Batch counts preserve positive reconciliations
without implying effects completed. Another overlapping call refuses as busy
without overwriting the in-flight result. A failed/uncertain call is NOT rollback
or authority to retry effects. Only a later explicit SAME-input reconciliation
may follow. UI/persistent operational history and authenticated configuration
changes remain separate work, not silently inferred from these status fields.

Close permanently refuses new collection/send operations, drains outstanding
collection/status/send operations, then closes the retained DB. A timeout leaves
it closing with the active publisher/ownership intact. Status still reports
closing and current send activity but no stale queue count. A later explicit
Close can finish draining. Closing never deletes keys/config/input or rolls back
a possible server commit. Reopening preserves retained input and does not send.

The real PG/mTLS/live-handler bridge now drives the public Session composition:
Retain -> full capacity -> first explicit SendOnce loses the response AFTER real
commit/sign -> uncertain status/retained exact row -> second explicit SendOnce
gets real replay -> verified atomic reconcile -> empty capacity -> closed with
no current count. Server checks exactly two requests and one original admission,
with zero started effects. Required marker `LIVE_SESSION_PG_MTLS_EDGE_REPLAY_OK`
adds to the existing live handler marker. Tests also cover no-file config refusal,
foreign-route/conflict/capacity failure, exact duplicate at capacity, copied last
status, busy concurrency, Close timeout holding ownership and reopen retention.
Five full local outbox race repetitions pass. This is isolated composition, NOT
GUI, enabled owner runtime, new Windows native or physical meter acceptance.
Runtime authenticated pairing/endpoint/key lifecycle, durable status UX,
all-handler ACK/session/shutdown, derived work replay, staged image/restore
compatibility and the joint secure-server/fresh EXE handoff remain open.

### Explicit read-to-retain collector (unwired, no polling daemon)

The separate opt-in Collector now joins a caller-owned PollReader to the scoped
Session. No startup/legacy supervisor constructs it. PollOnce invokes only Poll,
not source writes, rules, actuators, discovery, send or source Close. Reader
ownership and an appropriate read-only source configuration remain the caller's
responsibility; a narrow interface does not authenticate arbitrary supplied code.
The existing production supervisor, broker-ACK queue and local rules are unchanged.

One call requires a complete sample of the exact configured device/point/unit
set (1-256 points), with no duplicate, missing, foreign or nonfinite values.
Partial poll/error/cancellation refuses the WHOLE sample before retaining any
of it. A complete sample gets unique event IDs once and one gateway post-poll
UTC microsecond observation time. This is NOT the meter clock, synchronized
clock proof or an invented timestamp on replay. Frozen readings are now retained in ONE SQLite transaction as described below,
not a saved prefix. Any failed/uncertain batch retain leaves the SAME whole
sample unresolved in memory. A new PollOnce refuses before a source
read while that batch is pending. Only explicit RetainPending retries retention
of those exact identities, without polling, sending or generating new events.

This is deliberately NOT a no-loss claim before durable retention: the pending
batch is volatile and process death before confirmed Put can lose it. Status
makes pending count and retention-unresolved distinct from confirmed retained
count; it exposes no raw readings, source address or private key. Capacity full
never evicts. A committed-but-uncertain exact duplicate resolves through the
existing duplicate Put path. Durable collector intent/spooling and UI warnings
remain required before enabled runtime acceptance. There is no automatic retry
or background polling cadence in this adapter.

Stop permanently prevents new reads and drains an active call; timeout stays
stopping and does not pretend a blocked reader finished. It never closes source
or Session, clears pending or sends. Explicit RetainPending is allowed after Stop
because it does not touch the source. Caller must inspect unresolved pending and
drain Stop before replacing/closing source; then close Session separately. Poll
must honor context or have bounded IO. The tested existing Modbus TCP driver has
its own IO deadlines, not instant context-driven interrupt of each socket read.

Five local collector race repeats and five full outbox race repeats pass:
invalid/typed-nil/no-file config, complete-sample refusal, whole-sample capacity refusal,
no second poll while pending, exact pending identity/time, explicit retention
after Stop, duplicate-commit reconciliation, busy/Stop timeout/drain and closed
Session before source read. An actual disposable Modbus TCP fixture observes
only function3/4 reads, then verifies Session retention and exact reopen hashes.
Marker `ACTUAL_READ_ONLY_TCP_COLLECTOR_SESSION_REOPEN_OK`.

The real server PG/mTLS bridge now starts with an actual disposable function3
Modbus TCP sample -> Collector -> Session Retain -> first explicit SendOnce ->
actual server commit/sign -> deliberately lost response -> retained original ->
second explicit SAME-input request -> actual replay signature -> pinned atomic
delete. Server checks two requests, one original telemetry/processing row and
zero started effects using the exact collected evidence, not a prefilled event.
Required marker `LIVE_COLLECTOR_SESSION_PG_MTLS_EDGE_REPLAY_OK` joins the earlier
session/handler markers. Three local race repetitions pass. These are synthetic
loopback sources, not physical USB/meter/model/decoder/clock or owner proof.
All runtime authenticated pairing/key lifecycle/GUI/durable operational UX,
production ACK/derived replay, staged image/restore and joint handoff gates stay
open. No new runtime activation, owner update, schema or physical write occurs.


### Atomic complete-sample retention (unwired)

Collector now uses Session.RetainBatch -> Store.PutBatch, one bounded 1-256 row
transaction on the SAME unchanged processing-v1 SQLite schema. Session checks
every route before any store access. Store preflights all canonical identities,
rejects repeated identities within a request, compares retained duplicates by
exact topic/payload/hash, and checks capacity for only genuinely new rows. All
new rows commit together or return zero saved evidence. No prefix is reported
as retained on a later conflict, full capacity, insert failure or cancellation.
An uncertain commit still requires explicit retry of the SAME frozen whole
sample, never fresh IDs or a new source read. Existing exact duplicates do not
use new capacity. Single-row Put and older compatible readers remain unchanged.
Collector refuses construction when configured sample size exceeds the store's
total capacity, before any poll. No new schema, migration, startup, daemon,
external effect, send or automatic retry is introduced.

Five batch/collector race repetitions and five complete outbox race repetitions
pass. Tests cover invalid last row, duplicate identities, conflicting last row,
full capacity, failure at the second actual INSERT after the first INSERT,
rollback/reopen with no prefix, existing-plus-new at exact capacity, exact whole
batch duplicate at full capacity, foreign route refusal before retain, competing
local Store connections, and original single-row API reads of committed batches.
A child process exits without closing SQLite both after an uncommitted prefix
and after a complete batch commit; reopening sees zero or the complete batch,
respectively, and explicit same-batch retry preserves IDs/hashes/sequence.
Marker ATOMIC_BATCH_PROCESS_EXIT_REOPEN_OK. The uncommitted-prefix child stages
SQL directly to test SQLite process recovery, not a forced crash inside PutBatch.
Actual disposable TCP function3/4 collector retention/reopen and the real
Collector -> Session -> mTLS/PG lost-response explicit replay bridge still pass,
including three local race bridge repetitions.

This closes partial sample capacity/insert retention, NOT the interval between
source read and durable commit. Pending remains VOLATILE and not a durable retry
intention; process death before confirmed retention can lose the sample. No host
power-loss, physical meter, native Windows runtime, GUI operational recovery or
production no-loss acceptance is claimed. Durable collector intent/operator UX,
authenticated pairing/key lifecycle, production ACK/derived work replay, staged
image/restore compatibility and the joint server/fresh EXE handoff stay open.


### Opt-in read-only local recovery panel (no runtime activation)

Collector.RecoveryStatus samples the real Collector and Session without polling,
retaining, sending, reconciling or closing. It exposes bounded status/counts and
process-local last-send summary, not payloads, event IDs, source addresses,
endpoints, private paths or keys. Failed/cancelled reads return zero evidence.
The two objects are sampled separately, NOT an atomic snapshot or delivery
receipt. Observation time is the gateway clock, not meter-clock proof.

Local UI Info.StagedAdmission is a separately supplied opt-in callback. Existing
production callers leave it nil: the panel stays hidden and makes NO staged
status fetch or cadence; /api/admission-status returns404. Only GET/HEAD is
allowed, writes refuse before callback invocation. Opted-in probes get a one
second context deadline; callbacks must be cheap/cancellable and read-only. A
misbehaving callback cannot be forcibly interrupted by this context. Failures
return503 generic text without partial counts or error strings. Existing no-store,
CSP and content-sniffing/referrer headers apply. There is no network listener,
new authentication grant, startup registration or operational action here.

The read-only panel separates in-memory pending from saved rows, warns against
new reads/source replacement while pending, marks full capacity without eviction,
and distinguishes open/stopping/stopped and closing/closed session. It never
shows a current queue count after session closure starts. A last send is clearly
process-local; uncertain server commit needs SAME input explicit reconciliation,
not a fresh event or automatic retry. Signed admission is NOT rules/commands or
provider completion, and this store is separate from the legacy broker buffer.
The panel cannot recover or retry pending input. Pending remains VOLATILE before
confirmed commit; keeping the process open matters. It is not a durable journal.

Enabled local status reads run every5seconds with no overlapping fetch and a
3second browser timeout. Unavailable/malformed status clears prior counts and
observation time rather than showing stale evidence. This is a local loopback
preview cadence, not polling another person's logged-in external account.
Actual Chrome desktop1280/mobile390 renders were pixel-inspected for pending,
uncertain, closed and unavailable states, including after clearing prior data.
They use synthetic fixture JSON and are render/behavior evidence, not owner or
native runtime proof. Nine JavaScript regressions run the actual embedded HTML
functions in DOM tests for default-hidden/no-fetch, pending, all four last-send
outcomes, closed/no-stale-count, failure/malformed clearing, timeout and overlap.
Real Collector/Session capacity-failure and stopped/closed objects, no-secret
JSON, and handler opt-in/read-only/deadline/redaction pass three race repeats.
No start/stop/send/retry button, configured runtime callback, native installer
acceptance or hardware proof is added. Durable intent/operator actions,
authenticated endpoint/pairing/key lifecycle, production ACK/derived replay,
staged image/restore and the joint server/fresh EXE handoff remain open.


### Separate explicit collection journal (unwired, no migration)

NewJournalCollector is a second explicit opt-in constructor; ordinary
NewCollector stays memory-only. It opens a NEW separate SQLite journal, never
migrating/importing the retained or legacy queue. A strict two-table schema holds
one whole pending sample plus version and scope fingerprint. Scope fixes tenant,
gateway, device, exact point/unit map and canonical retained-store path. WAL and
FULL synchronous are required. Payload has a bounded length, exact canonical
bytes and SHA256, and every recovered reading must match the configured complete
sample, common original observation time, identities and measured quality.
Hashing detects accidental corruption, NOT a hostile local writer who can
replace both data and digest. This is not encrypted storage or source authenticity.

PollOnce freezes event IDs/time once, commits the WHOLE journal sample BEFORE
RetainBatch, and clears the journal only after a positive retained-store commit.
Full capacity leaves the exact journal sample intact. A failed/uncertain journal
save starts NO retention and reports journal-unconfirmed. A failed/uncertain
clear leaves exact recovery pending; retained rows may already exist. The next
explicit RetainPending saves/compares the SAME journal bytes, retains the SAME
identities idempotently and clears only matching journal content. No replacement,
eviction, automatic poll, send or retry exists. If another explicit send already
reconciled/deleted those rows, an explicit recovery can reinsert the same IDs;
the existing server admission dedup/replay contract still applies. Do not treat
pending and retained counts as disjoint or add them after an uncertain clear.

Opening/reopening only validates/loads the sample; it NEVER polls, retains or
sends. A new poll refuses until explicit recovery resolves pending. Dedicated
SQLite ownership is held across the journal collector lifetime, including Stop.
Close prevents ALL new collector calls, drains active work then closes/releases;
timeout keeps ownership until a later successful Close. Stop still permits
explicit retention, does not close caller-owned source/Session and does not
release journal ownership. Cooperating local processes using the same canonical
path and intact adjacent ownership sidecar exclude one another. Keep all journal,
SQLite WAL/SHM and ownership files in a trusted LOCAL directory. No networkfs,
hardlink/copy/rename/hostile-directory/distributed guarantee, no owner file move,
no upgrade of existing databases, and no native Windows claim is made.

Three complete local outbox race repetitions pass, including child process exit
WITHOUT cleanup after actual Collector PollOnce journal commit/capacity failure.
Reopen gets the exact original pending IDs/time/hash, zero new source polls or
sends, then explicit retention reuses those inputs. Marker
ACTUAL_COLLECTOR_JOURNAL_PROCESS_EXIT_EXACT_RECOVERY_OK. Save refusal causes no
retained rows/false durability; clear refusal preserves exact rows and explicit
retry/reopen preserves sequence; scope/schema/hash/payload mismatches refuse;
second cooperating owner and Close-timeout takeover refuse before a new read.
Stop keeps ownership; confirmed Close releases it. These are local process-exit
and close/reopen tests, NOT a host power cut or native/hardware acceptance.

The actual live bridge now reads disposable Modbus TCP function3 -> commits
journal -> actual retained INSERT fault -> closes/reopens collector and Session
-> explicit exact journal recovery with a reader that fails if polled -> real
mTLS/PG commit and lost response -> second explicit signed replay -> atomic
retained deletion. Three local race repetitions pass, two server requests, one
original admitted row and zero effects. The server test requires the new
LIVE_JOURNALED_COLLECTOR_PG_MTLS_EDGE_REPLAY_OK marker alongside existing markers.
No owner endpoint/pairing/key enrollment or runtime startup is wired.

Status adds pending_durability: none, memory, journal-unconfirmed or
journal-committed. The read-only panel distinguishes confirmed journal pending
from potentially volatile pending, warns to keep journal/ownership files intact,
labels overlapping recovery/retained counts, and still has NO recovery action.
Ten embedded-HTML JavaScript tests cover those branches. Desktop/mobile Chrome
pixels are synthetic render evidence only. This narrows the previously open
post-journal-commit restart gap, NOT the interval from source read to first
confirmed journal commit. That interval can STILL lose a reading. SQLite/device
power-loss semantics, full operational recovery UX, runtime authenticated
pairing/key lifecycle, production ACK/derived replay, staged image/restore and
joint secure-server/fresh EXE handoff remain open. No blanket no-loss claim.

### Reviewed local pending retention (unwired, no operator authentication)

Collector.ReviewPending creates an explicit process-local single-attempt review
of the existing frozen whole sample. It does not poll, retain, clear or send.
The review contains only a fresh opaque token, pending count and the existing
memory/journal-unconfirmed/journal-committed classification. It contains no
reading values, event IDs, route identities, keys or private paths. Classification
is not an independent disk check or a power-loss guarantee. Counts can still
overlap retained rows after a failed/uncertain journal clear.

RetainReviewed accepts only the current review from that exact Collector.
Replacement reviews, completed/failed retention attempts, a new poll and a new
Collector after reopen invalidate old reviews. Valid review is consumed BEFORE
journal/store IO, including on capacity/save/clear failure or uncertainty. A
second explicit attempt requires a fresh review of the SAME frozen pending
sample. Cancellation or busy refusal before the operation starts does not consume
it. A forged/stale/cross-collector/replayed token performs no storage/source or
network work. Concurrent same-token attempts permit at most one retention attempt.
Stop continues to allow review/recovery without reading the source. Close blocks
new calls. Existing RetainPending remains an explicit low-level API; this new API
does NOT prohibit direct callers or establish operator identity/permission.

The token is NOT an authentication credential or grant. Do not place it in URLs,
automatic status JSON or logs. No HTTP recovery endpoint, GUI action, startup
registration, scheduler, source replacement, discard or network send is added.
The existing local status listener can be explicitly bound off loopback and stays
read-only. Authenticated runtime/pairing and a separately protected operator
review/confirm boundary are prerequisites to exposing a recovery action there.
An on-screen preview or possession of a token alone must never grant that access.

Three whole-outbox local race repeats and three real-PG/mTLS live bridges pass.
The live bridge uses actual TCP sample -> journal commit -> retained INSERT fault
-> Collector/Session close and reopen -> explicit review -> forged-token refusal
-> matching reviewed retention of original identities/time -> explicit mTLS
admission/lost response/explicit same-input replay -> atomic retained deletion.
Required marker LIVE_REVIEWED_RECOVERY_PG_MTLS_EDGE_REPLAY_OK, two requests, one
original admitted row, zero effects. Additional tests cover review replacement,
no-pending refusal, stale/reopen/cross-collector/replay refusal, concurrent/busy/
cancelled requests, Stop/Close, capacity and clear uncertainty, volatile versus
unconfirmed pending, exact retained rows and no automatic poll/send/token leak.
These are isolated synthetic local tests, not native/owner/runtime acceptance.

Current review e29 CI44165217539 was RED solely on full npm audit. Go, compose and
web passed; earlier historical green7128 is NOT current security clearance.
GHSA-fc5q-39xc-vjpf affects locked picomatch4.0.7 in Vite/Vitest tooling; no patched
release was available at 18 November 2026 01:52 IST. Production-only audit0 and a
final nginx static-only image do NOT clear the full security gate. No suppression,
forced downgrade, workflow weakening or new permissions have been applied.

### Dedicated staged TLS transport (unwired, no owner endpoint)

NewAdmissionServer is a separate explicit opt-in constructor for the existing
certificate-bound admission handler. It opens NO socket and registers NO startup
route. Its caller must explicitly supply an authorized listener and separately
installed schema, signing authority, exact leaf/topic bindings and TLS keypair.
No enrollment, key generation, owner address, config flag or automatic activation
is added. Client certificate CA trust alone does not grant a telemetry route.

The dedicated server requires TLS1.3 with verified client certificates, a nonempty
explicit client CA pool, a matching unexpired non-CA server certificate with server
usage and hostname/IP SAN, and frozen exact certificate routes. It advertises only
HTTP/1.1, disables HTTP/2 and session tickets, and keeps header/read/write/idle
limits at5/30/30/5seconds with MaxHeaderBytes8192 (Go's parser adds its documented
read-buffer allowance; this is not an exact wire-byte cap). Handler still limits
the input body to8192bytes and its own1-30second operation deadline. Certificate
DER, parsed leaf, auxiliary certificate slices and client roots are detached from
caller mutation; the crypto.Signer object remains caller-owned and must remain
immutable/alive. This does not provide trust in an arbitrary key's storage.

Serve transfers an explicit listener only when its single invocation starts.
Nil/cancelled/reused calls refuse before taking a new listener. Cancellation
stops admission and drains active requests for up to2seconds, then closes remaining
connections if needed. DB lifetime must exceed draining. A shutdown/lost response
can follow commit; preserve SAME input for explicit reconciliation, never infer
rollback or retry external effects. No internal reconnect/restart/re-admission,
worker or external effects are added. HTTP server handshake diagnostics remain
available through the standard server logger; no keys or tokens are logged here.

Three local race repetitions exercise actual TLS1.3, missing client/foreign CA/
TLS1.2/h2-only refusal, verified but unbound client leaf403 before DB, oversized
headers431, real slow-header timeout, frozen root/leaf configuration, cancellation
with active-request drain, closed listeners and single-use refusal. Existing
real-PG/mTLS/edge bridge now uses this product server rather than only a test
server's TLS defaults: disposable TCP read, committed journal, retained INSERT
fault, close/reopen, explicit reviewed exact retention, server commit/lost response,
explicit signed same-input replay and atomic edge deletion. Three repeats pass;
required LIVE_DEDICATED_TLS13_SERVER_PG_MTLS_EDGE_REPLAY_OK, two requests, one
original admitted row, zero effects. The response-loss wrapper is test-only.

These are isolated local tests, NOT native/owner or operational endpoint
acceptance. Frozen routes require a new server for replacement; active hot
revocation, certificate/key enrollment/rotation, rate/concurrency/load limits,
TLS proxy support, authenticated operator GUI recovery, service startup and owner
activation remain OPEN. The full npm security gate remains RED as recorded above;
passing this transport does not clear that advisory or make a ready-to-update
server/fresh Windows EXE handoff. No owner installation was changed.

#### Correction: socket close does not confirm handler/DB drain

The initial dedicated server preparation could return nil after a forced
connection close while its handler was still active. That was NOT proof it was
safe to close the shared DB/signer. The corrected server tracks actual handler
entry/return independently from connection state. Shutdown permanently closes
admission before draining; later dispatches return503 without entering the
handler. A forced close with a still-active handler returns ErrAdmissionDrain,
never a successful drain. No new poll/send/effect/restart is triggered.

WaitDrained(ctx) is an explicit local wait for permanently closed admission AND
zero active handler calls. It refuses nil/zero-value/unstarted servers and honors
cancellation. If it times out, shared DB and signer must remain alive; there is
still no confirmed drain. It may confirm before the final socket teardown ends,
but no new handler can enter after admission closes. Existing in-flight commits
can still be uncertain to the client. This is not a rollback or effect receipt.

The cancellation-resistant-handler regression keeps a real authenticated TLS
request active after cancellation and forced socket closure: Serve must return
ErrAdmissionDrain, a short WaitDrained must time out, a new dispatch must refuse,
and only the original handler returning allows a later WaitDrained to confirm.
Exactly one handler ran. This is a controlled lifecycle test, not proof that every
DB driver or external provider always honors cancellation. Existing actual
PG/mTLS journal-reviewed exact-replay bridge remains separately required.
No owner service, automatic resource cleanup/retry, production startup, key
lifecycle, native installer or GUI acceptance is added. Full security gate remains
red and historical green results must not be used as current advisory clearance.

#### Per-instance transport and handler budgets (unwired)

The dedicated server now acquires one of64 connection slots BEFORE accepting a
socket. Slow/incomplete TLS handshakes therefore count, not only authenticated
HTTP calls. The wrapper does not create one waiting goroutine per peer. Closing
an accepted connection returns its slot exactly once. Listener Close wakes both
an underlying Accept and a full-capacity wait, so cancellation cannot strand
shutdown behind the budget. Listener ownership/lifecycle remains the same.

At most16 handler calls enter concurrently per server instance. Additional HTTP
calls return503/Connection:close/no-store without entering admission, waiting for
the global DB lock, queuing a future handler or retrying. This refusal means keep
original input, NOT permission to discard or manufacture new identities. A caller
may explicitly reconcile the SAME retained input later. Existing closing and
confirmed-handler-drain rules remain independent of these limits.

Excess connections may remain in the operating system's TCP listen backlog; the
budget does not promise immediate TCP refusal or an authenticated overload reply
before TLS. These are fixed local resource bounds, not per-tenant fairness,
request-per-second rate limiting, DDoS protection, distributed concurrency limits,
a throughput/SLA measurement or native/owner acceptance. Many server instances
multiply the bound. Ordinary kernel/TLS buffers, CA verification and logging still
consume resources; the header/body/deadline limits remain separately required.
No owner listener, startup enablement, database/schema/queue/key changes or
background retries are added. Full npm security audit remains red.

Three local race repetitions exercise exact pre-Accept capacity accounting,
repeat-Close/no slot leak, full-budget listener cancellation, real64 incomplete
TLS connections during shutdown, real mTLS16 blocked handlers plus a17th503,
no delayed handler execution/retry, and all existing drain/TLS regressions. The
controlled handler is test-only and never touches DB. The separate actual
PG/mTLS/edge journal-reviewed recovery/lost-response/exact-replay bridge continues
to pass with the product budgets in place. No general load acceptance is claimed.

#### Deny-only process-local leaf fence (not durable revocation)

AdmissionHTTP/AdmissionServer.RevokeRoute accepts only an EXISTING exact full-leaf
SHA256 binding and permanently denies NEW DB admission on that handler instance.
No add, replace, un-revoke, enrollment, certificate creation, route grant or
management HTTP endpoint exists. The frozen topic/route map remains unchanged.
A separate synchronized deny fence is checked immediately before DB admission,
after bounded body parsing. A body read begun earlier confers no reservation.

Calls that crossed this fence BEFORE denial can still commit and return a signed
receipt, or lose their response. RevokeRoute does not cancel, roll back, resend or
retry them. It returns an explicit RouteRevocation.Wait(ctx) handle. Wait confirms
only that earlier route handlers have returned, not rollback, effect delivery,
queue deletion or absence of a committed reading. Timeout is unconfirmed. Repeat
denial is idempotent; absent/nil bindings and invalid wait handles refuse. It does
not disclose route data, edit a file, touch DB or start a listener by itself.

IMPORTANT LIMITATION: this is PROCESS-LOCAL and NOT an operational revocation
system. A new server constructed from stale authority configuration can authorize
the old leaf again; the regression explicitly demonstrates that limitation.
Durable authenticated authority must exclude revoked bindings from EVERY future
construction before this can be exposed to an operator. No runtime caller uses
this method. Certificate enrollment, persistent revocation, rotation, owner
management UI and deployment remain open, as does current security acceptance.

Three race repeats exercise concurrent admission/denial boundaries, repeat deny,
unknown binding, wait cancellation/timeout and real mTLS403 before any DB access.
A separate real PG test holds the existing global admission lock, starts one
actual authenticated route request, observes it enter, denies the leaf, verifies
Wait times out, releases the lock, and verifies the earlier request commits ONE
original row and no effect. Only after that handler returns does Wait confirm;
a subsequent exact request returns403 with no signed receipt or extra row.
Marker LIVE_ROUTE_REVOCATION_FENCE_PG_COMMIT_NOT_ROLLBACK_OK. Existing real
PG/mTLS/edge journal-reviewed recovery/lost-response/same-replay remains separately
required. Controlled local tests do not establish native/owner/runtime acceptance.

#### Separate staged95 durable leaf-denial transaction (still not operator auth)

The separate `authorityschema` package embeds NEW
`0095_admission_denial_v1.sql`, its exact byte catalog and reviewed object shape.
It is NOT in the ordinary migrations directory or any startup path. Apply requires
an already exact94 database, shares the migration lock, rejects other DB clients
and unrecorded objects, and validates unchanged core93/94 plus new95 shapes inside
one transaction. Commit failure is uncertain and requires inspection, never blind
retry/repair/downgrade. Exact93 and exact94 public inspectors STILL REFUSE95.
No existing93/94 SQL/catalog/shape bytes or owner update behavior were changed.
This does not supply immutable old/new image, backup-restore or owner acceptance.

The explicit `AdmissionHTTPConfig.DurableDenials` option is FALSE by default.
When true, the verified full-leaf identity is attached privately to the existing
engine admission call. The SAME serializable transaction takes a shared lock on
the persistent singleton epoch and checks the exact denied-leaf table BEFORE any
retained replay lookup, plan capture, telemetry insert or signed receipt. Missing
schema/epoch, unavailable DB, denied leaf or serialization failure returns generic
HTTP503 with no signature. This is not a retry instruction. Reconcile the SAME
input explicitly, without retrying effects. No positive route grant is stored.

`Engine.DenyLeaf` is a deny-only in-process maintenance primitive with NO runtime
caller, management endpoint, owner authentication, token, enrollment, un-deny or
rotation. The eventual controller must authenticate/authorize the owner separately.
It increments the singleton revision and inserts the exact32-byte full-leaf hash
in ONE transaction. It cannot authorize a new leaf/topic. Confirmation means only
that the denial transaction committed. Earlier guarded admission transactions may
commit BEFORE that confirmation and their signed responses can still arrive AFTER
it. Denial does not cancel/roll back those commits or wait for response delivery.
Any commit error is uncertain, not permission for an automatic retry.

The epoch UPDATE matters: a serializable admission waiting on the existing global
advisory lock already holds a snapshot. Merely selecting a revocation table after
that wait could miss a denial committed meanwhile. Selecting the updated epoch
FOR SHARE forces that old snapshot to serialize-fail instead. Conversely, a request
that already holds the epoch's shared lock can finish its transaction before the
denial's UPDATE can commit. No external effects are called by either path.

Actual PG/mTLS tests cover an existing server and a NEW server/NEW database pool
using identical stale leaf-route configuration, exact replay refusal after denial,
an independently bound unrevoked leaf still working, missing/damaged authority and
strict95 drift/maintenance refusal. A real mTLS request blocked on global admission
before epoch check has its old snapshot refused after denial commits:
LIVE_DURABLE_DENIAL_OLD_SERIALIZABLE_SNAPSHOT_REFUSED_OK. Another actual TLS request
holds the epoch and blocks at telemetry insertion; denial waits, that request
commits ONE row, then denial commits and subsequent exact replay refuses:
LIVE_DURABLE_DENIAL_SERIALIZES_AFTER_ENTERED_REAL_TLS_COMMIT_OK. Reconstruction:
LIVE_DURABLE_DENIAL_PG_MTLS_STALE_RECONSTRUCTION_REPLAY_REFUSAL_OK.

The actual edge journal/reviewed recovery/PG/mTLS/lost-response/SAME-input explicit
replay bridge also runs through the new durable option before denying that leaf:
LIVE_DURABLE_DENIAL95_REVIEWED_JOURNAL_PG_MTLS_EDGE_REPLAY_OK. Legacy94 bridge remains
separate. Tests exercise code used by the transport, not an unrelated fake store.

LIMITS: this is durable denial only for explicitly guarded95 callers. Legacy
non-durable constructors and direct unguarded Engine/DB writers STILL BYPASS it;
a regression explicitly preserves that warning. Restoring an older database can
lose denials, so retaining/validating authority through restore and enforcing guarded
mode on every future runtime reconstruction remain activation gates. It is not
hostile-DB protection, certificate/key provisioning, authenticated operator authority,
provider rollback, edge queue deletion, native/owner deployment or a complete
revocation product. No GUI button or production callback was enabled. The old
process-local RevokeRoute/Wait contract remains separate and unchanged.

Security checkpoint Nov19: the historical npm audit failure was an advisory-state
change, not a patch. GHSA-fc5q-39xc-vjpf was withdrawn Nov18; unchanged full audit
reported zero in exact e6ca901 CI44385778520. This does not make arbitrary untrusted
globs safe. Go reachability reported zero called/imported findings with two unused
required-module findings. Historical green/red runs are not owner readiness.

#### Local95 maintenance evidence and actual logical backup continuity

The separate setupctl subcommands `inspect-staged-denials`,
`apply-staged-denials` and `verify-staged-denials` are LOCAL maintenance adapters,
not the user's normal setup/update GUI. No startup, Update action, HTTP endpoint,
GUI button or owner deployment calls them. Apply requires an exact bounded stdin
acknowledgement for `staged_denial_v1`, stopped writers and a verified backup,
plus explicit database configuration. These acknowledgements describe prerequisites,
NOT owner permission. Exact target, real stopped-writer fence, approved maintenance
and compatibility are still the outer controller's responsibility. Existing93/94
operators and packaged migration SQL/catalog/shape bytes remain unchanged.

Inspect returns version/status, epoch revision, denied-leaf count and a deterministic
SHA256 of sorted exact leaf hashes/timestamps plus epoch. No leaf IDs, keys, routes,
DB URL, payload or error details appear in successful evidence output. Runtime and
processing acceptance remain false. `authorityschema.InspectEvidence` holds the
shared migration lock and epoch FOR SHARE through strict schema inspection and
ordered reads in ONE transaction, blocking ordinary denial writes until its read
finishes. SQL lock/statement limits apply. It does not take a backup or activate
anything. Evidence is momentary and changes on further denial operations.

Verify compares the current strict95 state with independently preserved ORIGINAL
maintenance evidence. It rejects changed revision, content, count or exact row
timestamp, invalid format and lost authority. This is a logical continuity check,
NOT a signature, authentication, externally durable witness, freshness guarantee
or hostile-DB protection. A witness taken FROM the same backup being verified proves
nothing about whether denials were lost before that backup. Preserve its trusted
provenance independently and stop all writers before capture/backup. Equality does
not establish safety for future writes, images, telemetry, keys or the entire system.

`scripts/test-denial-authority-restore.sh` builds the actual current setupctl and
runs an opt-in isolated PostgreSQL integration test with actual pg_dump/pg_restore.
It creates95 via the compiled operator, admits one reading through the real guarded
mTLS server, denies that leaf, independently captures source evidence, and creates
a custom-format logical backup. It restores into a NEW EMPTY disposable database,
never overwriting the source. The compiled verifier confirms the original witness;
retained complete processing record, telemetry value, gateway serial and synthetic
source config match. A NEW server against the restored pool with stale route config
refuses exact replay unsigned with no extra row. It then deliberately deletes the
deny row in that scratch restore: schema inspection alone still passes, but BOTH
library continuity verification and the actual compiled verifier refuse. This is
why schema shape or a backup's own self-reported checksum is not sufficient.

Three actual local pg_dump14.24/pg_restore14 repetitions on isolated PostgreSQL14
pass with marker
ACTUAL_SETUPCTL95_PGDUMP_EMPTY_PGRESTORE_GUARDED_MTLS_DENIAL_CONTINUITY_OK.
Default full-suite CI runs the evidence/mismatch and operator argument tests, but
SKIPS this explicit binary-backup test unless its TEST_DENIAL_* paths are supplied.
Do not attribute the actual backup proof to ordinary CI. Earlier actual edge
journal/reviewed-recovery/PG/mTLS/lost-response/SAME replay and stale-snapshot
denial tests remain separately required. No provider effect or owner resource was
used. Local logical restore is NOT immutable old/new image compatibility, physical
backup/PITR, online/concurrent backup, Windows power-loss, cross-version PostgreSQL,
key/credential/secret restoration or an owner rollback/restore acceptance. Full
operational backup/restore and authenticated tenant-to-leaf grants remain open.

#### Existing current gateway enrollment guard in the admission transaction

The explicit default-false `AdmissionHTTPConfig.GatewayAuthority` option requires
`DurableDenials=true`; an invalid combination refuses at construction before any
DB access. It adds no certificate, key, grant, schema, management endpoint or runtime
startup. The existing enrollment path already writes a lowercase full-leaf SHA256
fingerprint on the exact tenant/gateway row after its admin-approved issuance. This
option checks that EXISTING association, rather than treating a constructor's frozen
route as proof of current enrollment forever. It does NOT establish how a new
operator should authenticate or authorize revocation/recovery.

After durable denial validation, the SAME serializable admission transaction locks
the exact gateway ID AND tenant ID row FOR SHARE, then requires active status,
edge kind, cert authentication and exact lowercase full-leaf fingerprint equality.
No wildcard, CN-only, serial-only, case-folded fingerprint or proxy header is an
identity fallback. A missing/changed association, moved tenant, revoked status,
direct/password gateway or unavailable/serialization-failed read refuses generic
HTTP503 with no signature BEFORE retained replay lookup, capture or insert. No
automatic admission/effect retry, provider call or database grant is made.

The gateway row lock lasts through the original transaction, including replay.
An update that commits before the lock is acquired is seen or makes the older
serializable snapshot fail; an update behind an already-entered transaction waits
until that transaction ends. As with durable denial, a previously committed signed
response may arrive AFTER an identity update. This is not handler-drain, cancellation,
retroactive rollback or provider-delivery evidence. DB deadlock/timeout/serialization
failure remains uncertain/refused, never an instruction to retry external effects.

Actual PG/mTLS tests cover each invalid current state, current server and newly
constructed server with stale route config, valid exact replay, durable denial still
winning, and zero effects. A request already waiting with an OLD serializable
snapshot on the global admission lock refuses after gateway status changes:
LIVE_CURRENT_GATEWAY_AUTHORITY_OLD_SNAPSHOT_REFUSED_OK. A real guarded TLS insert
blocked after gateway locking commits one reading BEFORE a waiting status update
can finish; subsequent exact replay refuses:
LIVE_CURRENT_GATEWAY_AUTHORITY_SERIALIZES_AFTER_ENTERED_TLS_COMMIT_OK. Current/new
server exact association proof:
LIVE_CURRENT_GATEWAY_AUTHORITY_PG_MTLS_EXACT_REPLAY_AND_RECONSTRUCTION_REFUSAL_OK.

The actual edge journal/reviewed-recovery/PG/mTLS/lost-response/SAME explicit replay
bridge runs in THREE modes: original94, durable-denial95 and current-gateway95.
Required third marker LIVE_CURRENT_GATEWAY95_REVIEWED_JOURNAL_PG_MTLS_EDGE_REPLAY_OK.
The explicit actual compiled setupctl + pg_dump/empty pg_restore test also runs with
this gateway guard, retaining source/fingerprint/processing/denial state and checking
the new server's refusal: ACTUAL_PGRESTORE_CURRENT_GATEWAY_AUTHORITY_GUARD_OK.
This backup proof is still LOCAL-only/opt-in, not ordinary CI or full restore acceptance.

IMPORTANT: legacy `GatewayAuthority=false` STILL bypasses current gateway status
when a static route permits admission; the regression explicitly demonstrates this
boundary even with durable denials enabled. Direct unguarded Engine/DB callers also
bypass it. Every future operational construction must require the guarded mode.
Existing DB association is not global cross-gateway fingerprint uniqueness, tenant
admin denial authority, hostile-DB protection, key rotation/enrollment/recovery UX,
broker ACL/session/manual-ACK replacement, immutable-image/restore compatibility or
owner deployment. No new GUI or existing enrollment/update behavior was enabled.

#### Fail-closed guarded server assembly, still no runtime activation

`NewGuardedAdmissionServer` is a separate explicit assembly path; it requires BOTH
`DurableDenials` and `GatewayAuthority` to be true rather than silently defaulting or
upgrading legacy construction. Invalid TLS/signer/route config refuses BEFORE DB
access. It reads exact95 catalog/core shape, then checks EVERY detached configured
route under one bounded serializable transaction with the same admission advisory
lock, durable denial epoch and current tenant/gateway row locks used for requests.
A missing/denied/moved/revoked binding, exact94, wrong catalog directory, drift,
cancelled context or old waiting snapshot returns NO server object. It performs
no migration/repair, authority write, listener open, provider call or internal retry.
No production startup calls it. Existing NewAdmissionServer/HTTP/direct engine/DB
callers remain explicitly outside this constructor guarantee.

This preflight is POINT-IN-TIME only. Schema inspection and route validation are
separate transactions, not a hostile-DDL fence. It is not a new operator grant,
tenant-admin recovery authorization, global fingerprint uniqueness or independent
backup freshness/continuity proof. A restored older denial state can still have
perfect shape. Independently preserve the original source witness and complete
full image/rollback/restore acceptance BEFORE any future activation. No existing
normal Update/exact93 migration behavior changed.

The assembled handler keeps BOTH per-request guards, not a cached preflight yes.
Actual PG/TLS tests admit once, mutate caller flags/routes without changing the
frozen handler, then change the gateway status AFTER construction and refuse exact
replay. Restoring gateway status does not bypass a subsequent durable denial.
Reconstruction with the now-denied configured leaf refuses before Serve. Tests
also validate multiple legitimate routes across tenants and zero authority writes,
reject one bad route among valid routes, and refuse a constructor blocked with an
OLD serializable snapshot after a gateway status change. Markers:
GUARDED_SERVER_EXACT95_EVERY_ROUTE_PREFLIGHT_REFUSAL_NO_WRITES_OK,
GUARDED_SERVER_REAL_PG_MTLS_PREFLIGHT_NOT_AUTHORITY_FROZEN_GUARDS_OK,
GUARDED_SERVER_MULTIPLE_CURRENT_ROUTES_ZERO_AUTHORITY_WRITES_OK and
GUARDED_SERVER_OLD_CONSTRUCTION_SNAPSHOT_REFUSED_OK.

The current-gateway95 arm of the actual edge SQLite journal/reviewed recovery/
PG/mTLS/lost-response/SAME replay bridge now uses THIS constructor. Legacy94 and
durable-only95 modes still run separately, not silently upgraded. The explicit
compiled setupctl/pg_dump/empty pg_restore proof also constructs the original
server through this path; after restored denial the NEW guarded constructor refuses
before any listener, with ACTUAL_PGRESTORE_GUARDED_SERVER_REFUSED_BEFORE_SERVE_OK.
The legacy constructor with both per-request flags still separately starts and
refuses that replay over actual TLS, proving runtime protection independently.
This binary-backup proof remains OPTIONAL LOCAL evidence, SKIPPED ordinary CI
without explicit TEST_DENIAL_* paths. This is not production/native/hardware or
joint server/fresh Windows installer acceptance.

#### Tracked-admin deny-only current-gateway quarantine, isolated controller only

`NewGatewayQuarantineHTTP` is a separate explicit default-off controller. NO normal
router/startup installs it. It changes ONLY the exact tenant/gateway status from
active to revoked, plus one audit row in the SAME bounded serializable transaction.
It NEVER calls global `DenyLeaf`, enrolls/rotates a key, grants access or unquarantines.
A reused fingerprint on another tenant's gateway is not globally denied or changed.
This is the current guarded-admission quarantine boundary, NOT broker certificate
revocation/disconnection, all-handler protection, rollback or full recovery UX.

The controller verifies its own HS256 bearer JWT using a detached copy of the
explicit existing trusted issuer secret (minimum32 bytes). It requires expiry,
non-future issued-at, subject, tenant, tracked session ID and admin role. Forwarded
HTTPS headers, caller-injected role context, API keys and assistant-marked requests
do not supply identity. Direct TLS is required, with no loopback plaintext exception.
Only POST /staged/processing-v1/quarantine-gateway with bounded JSON is recognized.
The exact gateway ID, canonical nonzero lowerhex full-leaf SHA256 and explicit
compared-current-identity boolean are required; unknown fields including body tenant
and trailing JSON refuse. A caller's comparison boolean is NOT proof of human
presence, physical possession, reauthentication or a new owner permission.

Before writes the SAME transaction locks the current exact-tenant user and tracked
session rows FOR SHARE. Both token and live role must be admin; disabled/default-
credential users, revoked/foreign/missing sessions, sessions not strictly newer than
password-reset cutoff, and customer-scoped administrators refuse. No missing-user
fallback exists. The current exact tenant/gateway must remain active edge/cert with
the expected fingerprint. Locks survive through status/audit commit. An old waiting
snapshot after demotion refuses. An already-entered authorized decision can commit
BEFORE a waiting session revocation or scope change; that is not response delivery,
retroactive rollback, handler drain or permission to retry. DB transaction deadline
is bounded by ten seconds AND the JWT's expiry. An expired session during a blocked
audit cancels and rolls back both status and audit in the actual PostgreSQL test.

IMPORTANT LOCK COST: user_customer_scope has no absent-row/per-user writer protocol.
The staged controller conservatively takes table SHARE NOWAIT BEFORE its first MVCC
snapshot. This fences absent as well as existing scope rows but temporarily blocks
ALL customer-scope inserts/updates/deletes until this bounded transaction ends.
An already-busy scope writer makes it refuse503 immediately. No existing scope writer
or production authorization behavior was changed. This conservative global scope
fence needs operational review before any future activation; it is not advertised
as scalable permission infrastructure. Live scope edits and session revocations
are demonstrated waiting behind an entered decision, then completing after it.

Actual PG/HTTPS tests use signed tracked-session tokens, deny demoted/disabled/
password-reset/scoped/foreign users and changed gateway bindings with zero status,
audit or global denial writes. Actual guarded mTLS admission commits one reading,
admin HTTPS quarantines the gateway once, existing admission refuses exact replay
unsigned, and reconstructed guarded server refuses before Serve. Blind repeated
quarantine returns409 with one audit only, not an automatic retry or success claim.
Another tenant deliberately reuses the leaf and keeps active status/current binding;
the global denial epoch/list stays unchanged. Synthetic audit INSERT refusal rolls
back the gateway change. Markers include:
QUARANTINE_LIVE_SESSION_ROLE_TENANT_BINDING_REFUSAL_ZERO_WRITES_OK,
QUARANTINE_ACTUAL_HTTPS_TRACKED_ADMIN_PG_MTLS_REPLAY_REFUSED_OTHER_TENANT_UNCHANGED_OK,
QUARANTINE_AUDIT_REFUSAL_ROLLS_BACK_GATEWAY_STATUS_OK,
QUARANTINE_OLD_ADMIN_SNAPSHOT_REFUSED_AFTER_DEMOTION_OK,
QUARANTINE_ENTERED_COMMIT_PRECEDES_SESSION_SCOPE_CHANGES_NOT_RESPONSE_DRAIN_OK,
QUARANTINE_BUSY_SCOPE_FENCE_FAILS_WITHOUT_AUTHORITY_WRITES_OK and
QUARANTINE_SESSION_EXPIRY_CANCELS_ENTERED_TX_STATUS_AUDIT_ROLLBACK_OK.

Commit/response errors remain UNCERTAIN; inspect current state/audit, never blindly
retry or change identity. The caller must provide bounded HTTP transport limits and
protect the existing issuer secret; no new token or permission was obtained. This
controller is tested on isolated95 but does not install/repair any schema. Exact95
and independently preserved restore continuity still precede any activation. The
existing denial-only witness does NOT fingerprint gateway status, audit, sessions
or customer scope, so it cannot certify preservation of this quarantine on restore.
Immutable image/full identity+authorization restore and recovery remain OPEN. Legacy
constructors/direct DB writers and already-entered admissions remain bypasses. No
runtime route, normal Update/exact93 behavior, owner deployment or UI was enabled.

#### Quarantine controller body deadlines and bounded active decisions

The isolated controller now accepts only exact HTTP1.1 path with no raw path,
query/force-query/fragment and completed direct TLS handshake. Exactly one
Authorization and Content-Type header is required; content encoding and declared
body length over2048 refuse before reads or DB. Unknown/chunked lengths still pass
through the existing MaxBytesReader. JWT verification remains before body/DB work.

Each constructed controller has FOUR active slots including slow body reads and DB
waiters; the fifth request refuses503 immediately with no internal queue/goroutine
or DB acquisition. Actual-connection read deadline is three seconds, write deadline
ten seconds, both capped by the verified JWT's expiry. The DB deadline uses that
SAME original request deadline, not a new ten-second budget after reading. A writer
without ResponseController deadline support refuses before reading/DB. Context
cancellation alone is not treated as a way to unblock arbitrary Body.Read. Synthetic
unit/PG recorders explicitly implement no-op deadline methods ONLY for those tests;
actual deadline/capacity acceptance uses real TLS connections and PostgreSQL.

THREE race repetitions cover actual slow incomplete TLS body input returning400
within the body bound without any usable DB pool, unsupported writer/duplicate
headers/encoded body/path aliases/protocol/handshake refusal, and four actual HTTPS
requests blocked on a real current-admin row. A fifth returns503 BEFORE another DB
waiter, with zero status/audit/global-denial writes. After demotion commits, all four
old snapshots refuse403, slots release, and a newly current admin decision succeeds
once. Markers QUARANTINE_ACTUAL_TLS_SLOW_BODY_DEADLINE_NO_DB_OK and
QUARANTINE_ACTUAL_HTTPS_FOUR_SLOT_FIFTH_REFUSAL_NO_DB_QUEUE_RECOVERY_OK.

These are per-handler request bounds, NOT pre-TLS socket/handshake/header limits,
per-tenant fairness, distributed rate limiting, a dedicated management server,
shutdown/drain or DDoS acceptance. The caller still needs bounded dedicated HTTPS
transport before any future route activation. Excess refusals themselves are not
proof a response reached the peer. Existing scope-table fence cost, uncertain
commit/response/no-retry rules, quarantine restore-witness gap, legacy bypasses and
all owner activation restrictions remain unchanged. NO runtime route was installed.

#### Default-off dedicated quarantine management HTTPS transport

`NewGatewayQuarantineServer` now assembles the tracked-session deny-only controller
with a dedicated bounded transport. No startup/router invokes it, and constructing
it opens no listener. The caller must explicitly supply a server certificate,
existing trusted session issuer secret, enabled engine, exact95 migration directory
and context. Invalid TLS/signer/secret/engine refuse before DB inspection; exact94
or damaged95 refuses before a listener-capable object is returned. Inspection is
point-in-time, not ongoing schema safety or an identity/authorization restore witness.
No migrations, grant/enrollment, global leaf denial or authority writes are performed
by construction. There is no hot reconfiguration, retry or automatic reopening.

Management uses direct TLS1.3, HTTP1.1 only, disabled session tickets, detached
certificate metadata and session-secret bytes. It does NOT request client certs:
admin authorization is the controller's self-verified tracked JWT and SAME-transaction
live user/session/scope/binding checks, never a telemetry client certificate. The
shared TLS validation helper retains admission's separate RequireAndVerifyClientCert
policy and frozen client roots. The caller still owns an immutable/live crypto.Signer.
TLS proxies/plaintext and exposing this as a production admin route are unsupported.

The new transport uses the existing one-shot admission lifecycle privately, without
its telemetry handler or routes: at most64 accepted sockets including pre-TLS peers,
16 active handler calls, and the controller's four active body/DB decisions. Excess
sockets remain in the operating-system backlog, NOT a prompt authenticated refusal.
Header timeout5s, total read/write timeouts10s, idle5s and header bound8192 apply;
Go's header parser may use its documented additional read buffer. The controller's
actual body3s/original request10s/JWT-expiry limits remain tighter where applicable.
No per-tenant fairness, network/distributed DDoS or upstream resource guarantee exists.

`Serve` consumes an explicitly opened listener once. Cancellation permanently closes
entry, allows up to2s graceful shutdown, then force-closes remaining connections.
`ErrQuarantineDrain` means actual handlers may still be active, not that DB work
rolled back or resources can be freed. Keep DB/signer alive until `WaitDrained`
confirms ALL tracked handler returns. It refuses before Serve starts. A committed
decision can still lose its response; inspect current status, never retry blindly.
Drain confirms neither response receipt nor undo of already-committed decisions.

Actual isolated acceptance covers exact95 construction/refusal and frozen TLS;
no-client-certificate HTTPS still requires JWT; TLS1.2/h2-only/wrong-root refuse;
oversized and incomplete headers are bounded; exactly64 counted pre-TLS accepts
leave a65th socket in the backlog and cancellation drains without reopening. A
noncooperative test handler proves forced connection close is NOT handler drain.
An ACTUAL HTTPS quarantine request blocked on a PostgreSQL user-row lock is canceled,
returns no success acknowledgment, drains and leaves gateway/audit/global denials
unchanged. Existing end-to-end guarded mTLS admission then admin quarantine then
replay/reconstruction refusal now uses this transport rather than a test HTTP server.
The actual four DB waiters/fifth503/demotion/refreshed-admin test also uses it.
THREE race repetitions include the new transport and existing admission lifecycle.
Markers include QUARANTINE_SERVER_DEFAULT_OFF_EXACT95_FROZEN_TLS_NO_RUNTIME_OK,
QUARANTINE_SERVER_ACTUAL_TLS13_HTTP1_HEADERS_NO_CLIENT_CERT_AUTH_OK,
QUARANTINE_SERVER_ACTUAL_64_PRETLS_65TH_BACKLOG_CANCEL_DRAIN_OK and
QUARANTINE_SERVER_ACTUAL_HTTPS_DB_WAIT_CANCEL_HANDLER_DRAIN_ZERO_WRITES_OK.

This advances separately constructed transport acceptance only. Runtime wiring,
secure enrollment/key custody/recovery, immutable old/new image and full
identity+authorization restore evidence, current native/physical hardware acceptance
and joint server/fresh Windows installer delivery remain OPEN. Existing exact93
Update behavior, migrations/catalog/shape, owner installation and activation stay
unchanged. The denial-only restore witness still cannot certify gateway status,
audit, sessions or customer scope. The conservative scope-table fence and legacy
constructor/direct-writer bypasses remain. NO production route is installed.

#### Selected authority maintenance continuity witness, not full restore acceptance

The separate LOCAL setupctl commands `inspect-staged-identity` and
`verify-staged-identity` now return/check a selected exact95 authority witness.
There is NO apply command, automatic startup, GUI route, restore or activation.
No existing denial witness semantics or normal exact93 Update guard changed.

The new witness hashes ALL columns/rows of12 fixed tables: tenants, customers,
sites, users, user_sessions, user_customer_scope, gateways, edge_identity_migrations,
edge_pairing_proofs, audit_log, admission_denial_epoch_v1 and admission_denied_leaf_v1.
It also hashes the existing catalog projection for those tables, including empty
tables: relation kind/RLS flags, columns/defaults, constraints/indexes and selected
trigger/rule/policy metadata. Core exact95 inspection is strict only for its own
catalog; other selected-table metadata is BASELINE-RELATIVE drift detection, not
validation against a new trusted full schema. Function bodies, full policy bodies,
roles/grants, sequences, database settings, device/source configuration, private keys,
issuer secrets, all other tables/files and immutable images are NOT certified.
No claim of full identity/authorization restore or key custody is made.

Canonical length-framed JSONB rows sorted with C collation, table names/counts,
UTC/ISO/UTF8 settings and selected metadata feed SHA256. Output contains only
version/status/table count/row count/digest and FALSE runtime/processing acceptance.
No identity/session/password-verifier row values are returned. Keep the witness
PRIVATE, since equality checks can reveal low-entropy changes. It is not a signature
or anonymized public data. It proves nothing about a hostile DB or compromised
operator, the witness's origin, backup freshness or state changes after inspection.
PostgreSQL14 same-version logical dump/restore is exercised; cross-major JSON/catalog
formatting and changed database locales are NOT acceptance evidence.

Capture the ORIGINAL witness independently BEFORE backup, with all writers stopped,
and preserve its trusted provenance outside the backup. Taking a baseline from
the restored backup does not establish continuity. The maintenance reader takes
SHARE NOWAIT locks on ALL selected public tables before data inspection, fencing
absent scope rows too. Busy writers refuse, not queue/retry. This temporarily blocks
ALL selected-table writes across tenants, so it is NOT a runtime check. A15s context
and10s SQL statements bound execution.100000 rows/table,1MiB per canonical data row
and64MiB cumulative catalog/row bytes bound accepted results. An oversized row is
refused without returning its content. Database JSON/sort work still uses database
resources; this is NOT a network/DB memory/DoS bound. Results at row-count/aggregate
byte ceilings have not been load-tested. Nil/canceled context, core schema drift,
invalid/malformed evidence and unknown/extra input refuse. Inspect accepts no input;
verify returns exactly the witness compared, not a later snapshot. No repair exists.

THREE race repetitions cover16 independent selected-state changes: gateway status,
fingerprint/tenant, session revocation/removal, user role/cutoff, absent scope insert,
audit change/removal, migration key digest, pairing proof digest, tenant/site/customer
and durable denial. Each changed state still passes core shape checks but rejects
the old selected witness. Non-denial changes deliberately STILL pass the old
DENIAL-ONLY witness, preserving that tool's narrower meaning. Busy user/audit writers
and even a zero-row scope insert refuse immediately; successful later inspection
confirms no leaked lock/change. Empty selected-table metadata drift and an oversized
canonical row refuse verification/inspection respectively. This is scoped synthetic
PostgreSQL evidence, not arbitrary hostile-writer/security acceptance.

The optional actual compiled-setupctl logical restore test now performs a real
constructed HTTPS admin quarantine before backup, adds tracked/revoked sessions and
a separate user's scope, captures independent ORIGINAL denial AND selected-identity
witnesses, then pg_dump custom format and pg_restore into a NEW EMPTY scratch DB.
Both actual operator verifiers return the exact original witnesses. Restored revoked
gateway/audit/sessions/scope, admitted record/telemetry and synthetic source config
remain. Guarded construction refuses the denied route; legacy enabled guards refuse
replay over actual mTLS. Changing restored revoked status to active still passes
core shape and old denial evidence, but selected verifier and actual setupctl refuse.
Restoring exactly the original status re-matches the independent witness. Existing
lost-denial negative remains. Marker:
ACTUAL_SETUPCTL95_SELECTED_IDENTITY_QUARANTINE_SESSION_SCOPE_AUDIT_EMPTY_PGRESTORE_OK.
This actual binary/dump test is OPTIONAL and skipped by normal CI without explicit
binary paths; do not present a normal green CI as running it. It passed locally
with PostgreSQL14.24 tools. Full immutable old/new images, rollback/restore/key and
all owner activation gates remain OPEN. Owner installation is unchanged.

#### Default-off composed guarded gateway runtime lifecycle

`NewStagedGatewayRuntime` now composes the guarded admission server and separate
deny-only management server. This is an in-process assembly API with separately opted-in explicit batch execution
(described below), NOT a new service,
startup caller, GUI switch, production route or normal Update path. Construction
opens no socket and performs no migration or authority write. Both explicit flags,
both current authority guards and the SAME enabled DB pool are required. A caller
must supply the independently preserved selected-authority witness and migration
directory. A30s constructor context bounds selected-witness verification, guarded
route preflight and management exact95 inspection. All are point-in-time reads,
not a single permanent snapshot or an authorization grant. The selected witness's
ALL-table maintenance lock cost remains, so construction is not a runtime probe.
The constructor cannot establish witness provenance or freshness; a witness read
from the same backup/DB still does not prove continuity. Neither a matching witness
nor schema shape bypasses current route binding or later request transaction guards.

The runtime has no source poller, derived worker/automatic provider execution, retry, hot
rotation, enrollment, restore, listener discovery or automatic restart. Existing
TLS/key/session and scope-table fence restrictions are unchanged. Both transports
retain separate authentication: telemetry requires its exact mTLS leaf/topic and
signs admission only, management requires its self-verified tracked live admin JWT
and may only quarantine a current gateway. A telemetry certificate is not an admin
session. The caller must keep DB and immutable keys alive until actual drain.

`Serve` accepts TWO caller-opened distinct listeners, validates them before taking
ownership, and consumes the pair ONCE. Nil/typed-nil/same-address/canceled/reused
calls refuse without taking new caller socket ownership. After transfer, any first
child exit cancels the sibling and permanently closes BOTH sockets, including the
case where that sibling sees cancellation before it starts. No replacement listener
is opened. Generic transport error avoids returning DB/key details. Parent cancel
also stops both. Previously entered transactions may already have committed, with
reply loss, so shutdown does not mean rollback or permission for an effect retry.

`ErrStagedGatewayDrain` reports an actually active handler or separately opted-in
explicit execution after child Serve exits.
Connection force-close is not actual handler completion. `WaitDrained` refuses
before Serve starts, waits for BOTH child Serve calls to exit, then confirms every
actually entered handler and opted-in explicit execution returned. A child canceled before it started has no handler
to drain. Keep shared DB/signers alive until this separate confirmation, even if
the TCP clients already saw a failure. It does not prove response receipt, restore
safety, no external effects elsewhere or reversal of committed admission/quarantine.

THREE combined race repetitions cover default-off/missing flags/different DBs/missing
witness, stale selected evidence and matching witness still refusing revoked route;
actual dual TLS admission then unauthenticated admin refusal then one tracked admin
quarantine then exact replay refusal; clean cancellation/drain; invalid/single-use
listener ownership and a closed listener canceling its sibling without reopening;
a deliberately noncooperative TEST handler proving sibling failure +force-close
is NOT drain or a retry; and an ACTUAL management HTTPS request blocked on a PG
user-row lock canceled with both sockets closed, actual handler drain and zero
status/audit/global-denial writes. Marker:
STAGED_RUNTIME_ACTUAL_BLOCKED_ADMIN_DB_CANCEL_BOTH_LISTENERS_ACTUAL_DRAIN_ZERO_WRITES_OK.

The actual current-gateway95 edge journal/collector/session bridge now uses this
composed runtime, with separate process-local94/durable95 legacy tests retained.
It covers synthetic loopback source Poll -> committed journal -> explicit reviewed
recovery -> retained SQLite input -> actual mTLS/PG admission whose first response
is deliberately dropped -> explicit SAME-input signed reconciliation, one original
record/plan, then actual sibling HTTPS admin quarantine and refusal of replay.
No automatic request is added, and failed/conflicting insertion returns no signature.
Marker LIVE_COMPOSED_RUNTIME_JOURNAL_EDGE_PG_MTLS_LOST_RESPONSE_EXPLICIT_SYNTHETIC_BATCH_ADMIN_QUARANTINE_NO_RETRY_OK.
This connects the accepted pieces in an isolated opt-in assembly, NOT owner runtime
activation, physical meter/clock evidence or all production MQTT ACK/session/derived
work acceptance. Secure key custody/enrollment/recovery, immutable old/new image
and full identity+authorization restore, current native/hardware and joint server/
fresh Windows installer handoff remain OPEN. Owner installation is unchanged.

Local validation scheduling note: only independent disposable-database and ephemeral
listener tests use t.Parallel, including new runtime/selected-witness tests and the
slow-header/body checks. Assertions and production limits are unchanged. This lets
the complete local ingest suite finish inside the command execution window. Earlier
time-ceiling attempts are unaccepted. Final combined runtime/edge-bridge/selected-
witness/header/body THREE race repetitions pass. The full server suite is run from
server/ with TEST_DATABASE_URL against the disposable local test schema; full ingest
has its independently completed result, reused by the final full server invocation.

#### Default-off guarded explicit derived-batch execution

`NewGuardedExecutor` is a separate explicit single-batch API, NOT a worker,
startup caller, scheduler, route or activation switch. Construction requires an
explicit enabled Engine, exact95 preflight and1-256 exact full-leaf/topic bindings.
Duplicate topics OR leaves refuse, including ambiguous rotations. It copies the
routes and verifies every current gateway/denial binding before returning. A15s
constructor bound and10s SQL timeout apply. This opens no socket, installs no
migration, writes no authority/history and sends nothing. It does NOT replace the
independent ORIGINAL selected-authority witness or establish restore continuity.
Frozen routes are prospective current execution authority, NOT proof of a retained
record's original TLS provenance. Legacy Engine/direct DB writers remain bypasses.

Each explicitly selected `ExecuteOnce` checks current tenant/gateway active-edge
certificate enrollment and durable leaf denial in the SAME serializable claim
transaction, BEFORE position/history/attempt writes. Missing/unmapped routes,
missing authority, changed fingerprint/kind/mode/tenant/status and durable denial
refuse with retained pending state and no provider call. Complete retained policy
comparison and sender preflight still apply. Guarded execution also checks both
authorities in a fresh serializable transaction before EACH external occurrence,
including after a retained delay; it commits that read decision before provider
I/O. A later denial cannot retarget the occurrence or cause an automatic retry.

Authority locks are deliberately NOT held across provider I/O. A quarantine can
commit while an already-entered external request is in progress and cannot undo
it. There is also an unavoidable check-to-SendOnce interval: this API is NOT a
linearizable external revocation barrier or proof that no request can enter after
an admin response. If a later occurrence is refused after claim, the whole batch
remains conservatively outcome_unknown, including occurrences not attempted.
Unknown/executing/completed batches never rearm. Before-claim refusal leaves pending
for inspection, not permission for unattended retries or changed identities.

Four concurrent calls per constructed executor, no queue, cap admission before
DB access. An original30s call deadline includes claim, delay, policy/authority and
sender time, with at most10s per sender occurrence and a separate best-effort3s
unknown checkpoint. Caller cancellation can be shorter. An arbitrary noncooperative
Sender cannot be forcibly stopped: its call and capacity slot stay active until
actual return. Keep pool/Sender resources alive and wait for every caller. A standalone executor is NOT included in another composed runtime's WaitDrained.
The separately opted-in runtime assembly described below tracks only its OWN
executor calls through runtime.ExecuteOnce, not calls through unrelated objects. No effect goroutine is started automatically.
Multiple constructed executors have independent caps, not a global fairness bound.

Isolated actual composed-runtime acceptance performs mTLS admission followed by
tracked-admin HTTPS quarantine: before claim, the guarded batch leaves pending,
zero history and zero synthetic effects; between occurrences, only the first
synthetic acceptance exists and batch/history become outcome_unknown. Replay
admission refuses too. A real PostgreSQL gateway-row-lock waiter cancels without
claim/history/provider calls. Four actually entered noncooperative synthetic
senders keep all slots after cancellation, the fifth refuses and remains pending,
and all four later return unknown after explicit test release. Concurrent DB claims
may legitimately serialization-fail without retry; the capacity fixture enters
claims in fixed sequence before holding four sender calls concurrently. THREE
combined races cover guarded execution, original executor and actual killed-process
no-resend tests plus the composed runtime admission/quarantine path.
Markers: GUARDED_EXECUTION_ACTUAL_COMPOSED_MTLS_ADMIT_HTTPS_QUARANTINE_PENDING_NO_IO_AND_BETWEEN_UNKNOWN_NO_RETRY_OK,
GUARDED_EXECUTION_ACTUAL_GATEWAY_LOCK_WAITER_CANCEL_ZERO_CLAIM_HISTORY_PROVIDER_CALLS_OK,
GUARDED_EXECUTION_FOUR_ACTUAL_SENDERS_FIFTH_BUSY_CANCEL_HOLDS_SLOTS_UNTIL_ACTUAL_RETURN_NO_RETRY_OK.
The explicit legacy Engine pending-after-revocation bypass is reproduced and
preserved, NOT hidden as a full production fix. Only synthetic providers are used.
No owner activation, worker/startup, MQTT ACK/session change, secure enrollment,
image/restore acceptance, physical device write or joint installer handoff follows.

Local scheduling for this slice also parallelizes independent disposable-database
executor tests only. No assertion, sender deadline, production concurrency limit
or retry policy changed. An initial full-suite process exceeded the execution
window and is unaccepted. The complete ingest suite then finished independently;
the final full server invocation reuses that completed ingest test result. Its
shared disposable test DB schema was reset, never an owner database.


#### Composed runtime opt-in execution and actual resource drain

The existing default-off `StagedGatewayRuntimeConfig.Execution` may now explicitly
supply guarded batch execution. Nil preserves transport-only behavior. Enabled
execution must use the SAME DB pool, migration directory and exact complete frozen
leaf/topic set as admission; missing/extra/different bindings, disabled execution
or engine refuse construction. The independent ORIGINAL selected-authority witness
and existing admission/management guards remain required. New constructs the
separate guarded executor under the same30s constructor deadline, opens NO socket,
claims NO record and makes NO provider call. Current schema/route checks still do
NOT establish witness provenance, full restore acceptance or historical TLS origin.

`runtime.ExecuteOnce` is an explicit in-process call selecting one retained batch,
NOT a worker, scanner, HTTP route, authenticated admin action or permission grant
for a sender/recipient. It refuses before Serve, when execution is omitted, after
shutdown and after lifecycle cancellation. Admission itself never invokes it.
The caller still supplies its sender and original event identity. Existing guarded
four-slot/30s/one-attempt/policy/current-authority/uncertainty semantics apply.
Routes are detached from caller slices; no hot mutation/reopen/retry is introduced.

Runtime owns a child lifetime. A parent cancellation or either child transport exit
permanently seals execution entry and cancels entered batch contexts. Individual
caller cancellation affects only that batch, not otherwise-live HTTPS transports.
Context cancellation does NOT prove claim rollback or external-effect cancellation.
Each admitted runtime execution remains counted until its actual call returns,
including a noncooperative Sender and the existing best-effort unknown checkpoint.
If transports stop while a batch is still entered, Serve returns ErrStagedGatewayDrain.
WaitDrained requires BOTH child Serve exits, ALL actual handlers and ALL runtime
execution calls to finish. Keep DB/keys/sender resources alive until then. A failed
or timed-out wait leaves entry permanently shut; later explicit waiting is allowed.
This is not client receipt, backup safety, undo or an atomic external revocation
barrier. Standalone executors/legacy calls elsewhere are NOT covered by this drain.

Isolated acceptance uses actual dual TLS runtime admission, explicit batch execution,
then tracked-admin HTTPS quarantine between synthetic occurrences: exactly one
synthetic acceptance, durable outcome_unknown/history, no retry and admission replay
refusal. Constructor mismatch/default opt-out/before-start/after-close and frozen
route tests pass, with admission alone retaining pending/no history. Parent cancel,
caller cancel and actual listener failure each cancel an entered TEST Sender that
deliberately ignores cancellation until release. Both sockets close, Serve reports
undrained, WaitDrained times out and refuses false completion; only actual sender
return records unknown and permits final drain. No second occurrence is attempted.
A real PostgreSQL gateway-row-lock claim waiter is canceled by runtime shutdown:
actual drain, retained pending, zero history/claim/provider calls.
THREE combined race repetitions also cover prior transport/guarded-executor/original
executor/killed-process evidence. Markers:
COMPOSED_EXECUTION_MTLS_ADMIT_EXPLICIT_BATCH_ADMIN_HTTPS_QUARANTINE_ONE_SYNTHETIC_EFFECT_UNKNOWN_NO_RETRY_OK,
COMPOSED_EXECUTION_LISTENER_PARENT_CALLER_CANCEL_ACTUAL_SENDER_RETURN_REQUIRED_BOTH_TRANSPORTS_CLOSED_NO_RETRY_OK,
COMPOSED_EXECUTION_ACTUAL_PG_CLAIM_WAIT_RUNTIME_CANCEL_ACTUAL_DRAIN_ZERO_PROVIDER_HISTORY_WRITES_OK.

This connects explicit derived-batch lifetime to the isolated runtime. No production
startup, scheduler, automatic effect selection, real provider recipient, owner
activation, migration or normal exact93 Update behavior changes. Full immutable
old/new image and authorization/key restore, secure enrollment/key custody/recovery,
production MQTT ACK/session behavior, current native/physical hardware and joint
server/dashboard-fresh-Windows-installer handoff remain OPEN. Owner PC is unchanged.

The current-gateway95 actual edge journal/collector bridge now also opts this
runtime into explicit execution. After synthetic Poll, committed journal,
reviewed recovery, retained SQLite input and mTLS/PG first-response loss, explicit
same-input signed reconciliation leaves exactly one original pending record with
zero processing history. An explicit runtime call consumes that actual retained
collector reading with two SYNTHETIC notifications, records completed once, and
refuses a second call without another synthetic effect. Sibling tracked-admin
HTTPS quarantine then refuses exact admission replay. Old94/durable95 bridge
modes remain separate. This is isolated composition evidence, not a scheduler,
real provider delivery, owner permission or physical sensor acceptance.

Local validation scheduling: the actual edge bridge and independent test-only
forced-close listener case now run in parallel with other independent fixtures.
Each owns its DB/listeners/temp files and child environment. Assertions, product
limits and retries are unchanged. One earlier final full-suite attempt exceeded
the command window and is unaccepted. The complete ingest suite was then finished
independently and its successful cached result is reused by final full server tests.
Only disposable local test schema resets are used, never an owner DB.

A final parallel race run exposed an existing aggregate drain classification race:
a child may report its explicit undrained sentinel, then its last handler returns
before the runtime reads active counts. The old aggregate path collapsed that
child sentinel into generic runtime failure. Runtime now conservatively preserves
either child's ErrAdmissionDrain/ErrQuarantineDrain as ErrStagedGatewayDrain,
including wrapped errors, even when the later count is zero. WaitDrained still
supplies actual positive lifetime evidence. The red stress run is unaccepted;
corrected THREE combined race repetitions pass without changing assertions or
limits. No uncertain child result is relabeled successful merely by count timing.

#### Actual composed runtime crash and same-key reconstruction acceptance

The current isolated composed runtime now has actual child-process crash evidence,
not only the earlier direct Engine test. The child starts both real TLS transports,
performs mTLS admission and explicitly enters one retained batch. At two separate
checkpoints it SIGSTOPs: after durable claim but before a first synthetic effect,
or after one synthetic provider acceptance recorded in a separate test table. The
parent confirms the operating-system stopped state, sends SIGKILL and verifies
actual signal termination. No graceful shutdown/unknown checkpoint is pretended.
The retained plan/attempt and processing_started history remain executing, with
zero or one synthetic receipt respectively and no processing_completed history.

A fresh runtime is built with the SAME ephemeral TLS leaf/server/receipt-signing
keys and the independently captured ORIGINAL selected-authority witness from
BEFORE the first runtime admission, not a witness regenerated from the crashed DB.
These are synthetic keys only, held in a mode0600 private temp fixture and never
printed, published, sent to a provider or used by startup. This is NOT a secret
storage/recovery implementation or proof of key custody on an owner machine.
Actual mTLS same-input reconciliation returns a signature verified against that
original receipt key and the exact original input binding/state executing. It
never labels that state delivered. The original attempt ID remains, explicit
runtime execution refuses ErrState without a new synthetic call, and the original
zero/one synthetic receipt count is unchanged. A later separate durable leaf
denial also refuses admission replay. The reconstructed runtime then cancels and
actually drains. No takeover/rearm/retry, new identity or authority change repairs
the killed batch. Planning/attempt uncertainty remains available for inspection.

Marker:
ACTUAL_COMPOSED_RUNTIME_SIGSTOP_SIGKILL_ORIGINAL_WITNESS_SAME_KEYS_MTLS_RECONCILE_EXECUTING_NO_TAKEOVER_NO_RESEND_OK.
THREE combined race repetitions include this test, original killed-process and
execution tests, actual collector/journal/mTLS lost-reply bridge, composed shutdown
and guarded authority/quarantine cases. This is isolated Linux process/PG evidence,
not Windows SCM/reboot/physical meter, load/soak or production startup acceptance.

The actual compiled setupctl/PG14 logical restore script is also rerun locally:
selected authority/quarantine/sessions/scope/audit, independent denial witness and
new-empty-DB pg_dump/pg_restore acceptance still pass. The actual old/current/old
API compatibility script passes with previous-main89/current binaries on staged94,
authenticated retained identity/source reads and HTTP write/retry. These OPTIONAL
scripts are skipped by normal CI unless their binary-path inputs are supplied.
They are NOT immutable old/new container images, full95 downgrade or owner restore
acceptance. No exact93 Update guard, migration catalog/schema, runtime behavior or
activation default changes in this crash-acceptance slice. All remaining secure
key/enrollment/recovery, full immutable image+authorization restore, production
MQTT ACK/session, current native/hardware and joint server/fresh Windows EXE gates
remain OPEN. Owner installation and completion-only delivery preference remain.


Local validation for this crash slice uses exhaustive deterministic disjoint
ingest shards: all130 top-level tests, fixed source hashes and complete results
are recorded in docs/validation/composed-runtime-crash-local.json. Shards pass
46.593s /40.204s /59.880s; all other server packages pass (cached results retained
where Go permits). Separate THREE combined crash/runtime/guarded/drain race
repetitions pass68.961s. Earlier attempts at a single local full ingest or
full server invocation exceeded the execution window without a complete result
and are unaccepted. Incidental test-scheduling changes were reverted. This is
sharded local validation, NOT a literal full-suite pass; shared-state/order
interactions across shards remain a limitation until a complete run finishes.
The review checkpoint does not establish product readiness.


#### Opt-in redacted retained-input inspection on staged management transport

The deny-only management transport can now separately opt in ReadOnlyInspection.
False preserves its original deny-only HTTP surface. No startup, normal router,
installer, GUI or owner configuration enables it. NewGatewayInspectionHTTP also
requires an explicitly enabled engine, trusted tracked-session verification key,
direct HTTPS and deadline-capable bounded transport. The existing constructor
still requires exact95. No update/migration catalog or exact93 guard changes.

POST /staged/processing-v1/inspect-input takes only gateway_id, event_id and
observed_at. It refuses unknown/duplicate/case-alias/null fields, trailing data,
sub-microsecond identity, oversized bodies, queries and alternate protocol/path
forms. It independently verifies an expiring HS256 admin JWT and live matching
user/tracked session, credential cutoff and unscoped administrator status. It
never trusts proxy headers, client certificates, injected role or AI/API-key
markings. The tenant comes ONLY from the verified session. Missing, foreign,
gateway-mismatched and corrupt retained evidence has one generic not-found
response, without echoing stored data or parsing/DB errors.

The response is a redacted processing summary: state, quarantine reason, whether
an attempt started, planned occurrence count and blocked-stage count. It always
reports delivery_confirmed=false and retry_permitted=false, including completed.
It omits the full plan, input reading, definitions, message/recipient, secrets,
leaf/receipt keys and attempt ID. It never selects/claims work, calls a provider,
repairs a record or writes persistent state/audit. Historical inspection remains
possible after gateway revocation, separately from admission authority. It is
not a new action grant, a delivery receipt, general event listing or recovery UX.

Like the existing deny-only controller it share-locks current user/session rows
and conservatively share-locks the entire customer-scope table for a bounded
serializable transaction. This briefly blocks ALL customer-scope edits. Current
authority and retained state are a transaction snapshot, not perpetual authority
or a promise that no processing changed after the snapshot. Each inspection
controller has four slots including body/DB waiters, no queue, 2048-byte bodies,
3s body/lock bounds and 10s request deadline capped by token expiry. With inspection
opted in, management has separate four-decision/four-inspection slot budgets;
the shared transport still caps16 actual handlers and64 accepted sockets. No
secret/key custody, enrollment or new production activation claim is made.

Isolated actual composed-runtime HTTPS checks inspect pending, executing during
both synthetic occurrences, completed and post-revocation states, with redaction,
unchanged occurrence/history/audit counts and real cancellation/drain. Actual
HTTPS four-row-lock-waiter saturation refuses the fifth request without queueing;
concurrent committed demotion prevents disclosure and capacity recovers. Real
session-expiry DB wait cancellation, scoped-admin refusal, same-token current
revocation/demotion/cutoff and tenant binding, corruption refusal and retained
outcome_unknown/no-retry evidence are separately checked. An initial test wrongly
expected processing_started history to remain after completed replaces that
history outcome; that test expectation was corrected. The red run is unaccepted.
Existing product history semantics were not changed. No owner service or external
provider was contacted. Full readiness and joint server/fresh Windows installer
handoff remain held.


Validation checkpoint: THREE combined inspection/runtime/guarded/quarantine race
repetitions100.609s pass. Exhaustive disjoint137-case local ingest shards pass
42.017/41.588/38.533s, all other server packages pass on a fresh empty disposable
PG14 database (API44.173s), edge/vets/build/docs and npm audit0 pass. Exact names,
fixed source hashes, selection and complete result summaries are retained in
docs/validation/retained-inspection-local.json. This is SHARDED local validation,
not a literal local full-suite pass; shared-state/order interactions remain a
limitation. A prior other-server run reused a dirty test database and failed on
duplicate fixed fixtures and stale gateway state; that run is unaccepted. The
successful rerun used a new empty DB, without weakening any assertion. Remote
literal full-suite evidence is still required for acceptance of this review tip.


#### Actual killed composed batch through independent logical restore

The optional local compiled setupctl/pg_dump/pg_restore acceptance now joins the
composed runtime crash and logical restore paths. Both real child checkpoints
are exercised: after retained claim before any synthetic effect, and after one
synthetic acceptance. Parent verifies actual OS stopped state, SIGKILL and signal
termination. After the kill, the compiled operator verifies the ORIGINAL selected
identity witness captured before first admission, not a witness read from backup.
The source is dumped with writers stopped and restored into a NEW EMPTY scratch
DB. The compiled operator verifies that same independently held witness there.

The restored runtime uses the SAME separately held synthetic TLS and receipt
keys. Retained plan, original attempt and executing quarantine compare exactly
with source evidence. Actual mTLS same-input reconciliation has a signature
verified using the original receipt key and exact original binding/state. Explicit
ExecuteOnce refuses ErrState without another synthetic acceptance. Zero/one
receipt count stays unchanged. The restored tracked admin session can inspect a
redacted executing/no-delivery/no-retry summary over actual management HTTPS.
Later destination durable denial refuses replay; cancel/WaitDrained confirm
actual runtime drain. Source witness, retained record and original synthetic
receipt count are independently rechecked unchanged after destination operations.

scripts/test-denial-authority-restore.sh compiles setupctl and explicitly runs
both the existing denial/session/scope/audit restore case and the new killed
composed runtime logical restore case under race checking. The new test skips
normal CI unless the three actual binary paths are supplied. Normal CI must NOT
be described as running this optional restore branch. The same-DB crash proof
now additionally exercises real session-admin redacted inspection after restart.

This is isolated Linux/PG14 logical restore only. It does not back up/restore keys,
prove encrypted secret custody, authenticate witness provenance beyond this
synthetic harness, restore database owners/grants (dump uses no-owner/no-privileges),
run immutable old/new images, prove full authorization or cross-major restoration,
accept an owner recovery workflow, or enable any startup/worker/installer path.
Production code, exact93 Update guards, catalogs, migrations and defaults remain
unchanged in this test/docs/script slice. All owner-readiness and joint delivery
gates previously recorded remain open.


Local acceptance: actual compiled operator/PG14 logical restore set8.365s PASS,
including killed runtime4.94s and prior authority restore2.40s. Two fixed disjoint
race groups each repeat THREE times32.775/77.845s PASS. An earlier broad combined
race command exceeded the execution window without result and is unaccepted.
Exhaustive normal ingest138-case disjoint shards39.956/44.585/46.801s PASS, optional
binary-gated tests skipped there and run separately as stated above. All other
server packages pass on fresh h139 scratch DB (API39.916s), edge/vets/build/docs/
script syntax and npm audit0 pass. Manifest docs/validation/killed-runtime-restore-local.json
records fixed source hashes, exhaustive normal names, skipped optional names,
separate race selections/results and explicit limits. This is sharded local
normal-suite validation, NOT a literal local full-suite run. Cross-shard/race-group
shared-state/order interactions remain a limitation. Literal remote normal full
suite is still awaited, and will not imply optional restore execution in CI.

#### Saved source setup: read-only recovery refresh

The existing dashboard saved-setup panel had an actionable recovery gap: an
uncertain Add another source response told the user to reload saved setups but
provided no reload control while a saved list was present. The panel now has an
explicit GET-only Reload saved setups control. It hides stale links/actions while
loading and retains the current component's per-gateway no-resubmit guard across
successful, failed and missing-result reads. Unknown outcomes stay visible on
all rows for that gateway. Independent concurrent gateways have independent busy
labels. A read does not create/redeem a claim, replace identity, create another
source session, auto-open a recovered row or prove which request created it.

A missing result among the latest50 sessions is not proof that a request failed.
The UI says to keep the page open and ask for help rather than start another
setup. This is NOT durable cross-tab/remount/page-reload deduplication or complete
owner recovery. Existing server idempotency and authorization paths are unchanged.
No source polling, managed command, runtime activation or update default changed.

New focused tests first fail3cases against the prior dccd84e component and pass
all5 after the fix. Full local web suite70files407tests, TypeScript/Vite build and
production npm audit0 pass. Actual Chromium rendering of the real component with
synthetic fetch responses was inspected at1200px desktop and390px mobile widths:
uncertainty, refresh, recovered Continue link and disabled action fit without
horizontal overflow. That browser flow observed GET,one explicit POST with lost
response,GET only. UI mocks do not establish actual server integration, owner
Windows/hardware, secure secret recovery or joint installer handoff acceptance.
See docs/validation/saved-setup-refresh-local.json for fixed source hashes and
complete local validation results. Backend suites are not rerun locally for this
UI-only slice. The previous dccd84e normal full-server remote gate separately
passed CI44864727438 (API66.211s/ingestprocessing177.295s), not the optional local
logical-restore branch. This new review tip still needs its own exact CI result.

#### Secure pairing: stale-read and uncertain-decision controls

The existing pairing panel kept old request rows and a checked fingerprint after
an attempted reload failed. It also relied only on asynchronous React busy state,
so same-render clicks could submit multiple approve/revoke decisions, and a lost
decision response immediately re-enabled the old pending row. This UI-only slice
clears rows/comparisons before every read and uses a synchronous in-flight guard
plus a per-request attempted set for the current component lifetime. Approval
still requires an explicit comparison of the exact displayed fingerprint.

An unconfirmed approve OR revoke response keeps both decisions and comparison
blocked for that request, including after pending, failed, missing or issued
reads. Reload is GET-only and cannot reset the attempted set. Observed request
state is labelled separately from confirmation of a lost decision response. No
new decision is inferred from a missing request among the latest100 unexpired
rows. A successful prior decision also cannot be silently rearmed by a later
pending snapshot. The page says to keep the edge service stopped and ask for
help before another decision. This is conservative component-lifetime protection,
NOT durable cross-tab/remount/reload deduplication, server authority, secret
custody, broker connectivity or a complete recovery workflow. Existing server
identity/CA/ACL, fingerprint matching and all update/default paths are unchanged.

The new5focused cases first reproduce4failures against the accepted c7a15e3
component, then all5pass after the correction. A transient local JSX parse typo
prevented a run from reaching tests; that attempt is unaccepted. After fixing it,
full local web70files411tests51.35s, TypeScript/Vite build and production npm
audit0 pass. Real Chromium pixels at1200px desktop and390px mobile were inspected
for failed-read, pending-unknown and observed-issued states, including complete
fingerprint/confirmation/action area. No horizontal overflow. Synthetic browser
requests:GET,GET(failed),GET,one explicit POST with lost response,GET. No second
POST or real certificate request was sent. This is actual component/browser with
mock responses, not server/hardware integration. Fixed hashes/results/limits are
in docs/validation/pairing-decision-review-local.json. Backend suites were not
rerun locally for this UI-only slice; exact new remote CI is a separate gate.
Owner installation, all readiness gates and joint fresh installer handoff stay
open. Prior accepted c7a15e3 full normal CI44883147038 is not this tip's acceptance.


#### Actual browser/API/SQL committed lost-response recovery

The optional TestIntegrationBrowserLostSetupAndPairingResponses now crosses the
actual Chromium/React/api-client boundary via loopback Vite proxy to actual HTTP
handlers, signed JWT, tracked session, active-user and customer-scope middleware,
and a fresh PostgreSQL database with all93 migrations. It uses no response mocks.
The server wrapper lets each real handler finish its commit, then closes the
connection before the status/headers/body can reach the browser. Source201 and
pending-revoke200 commits are checked independently of the browser report.

One explicit Add another source POST loses its response. The unknown-state
control stays disabled and a GET-only reload exposes the exact new DB session ID
in the actual Continue link. One explicit pending-pairing Revoke POST also loses
its response. Both decisions stay disabled, GET observes revoked, and the page
still distinguishes observed status from confirmation of the lost decision.
There are exactly two POST paths,2sessions/1gateway/0enrollmenttokens/2auditrows/
1completedsourceidempotencyrow; the original gateway fingerprint is unchanged.
Missing JWT401, live demotion403, tracked-session revocation401 and both reads
under restricted customer-scope403 are checked through the real HTTP middleware.

Local opt-in race test4.846s and THREE repeated race runs9.922s PASS; normal API
suite32.588s and go vet ./cmd/api PASS. Initial harness-only token-bootstrap401
and navigation-readiness failures are unaccepted; Page.enable and read-only
readiness fixes precede the accepted runs. No write/click retry was added.
Actual full desktop/mobile source/unknown-pairing/observed-revoked pixels were
inspected at1200/390px with no horizontal overflow. The runner uses a fresh
browser profile, a private0600 config with a short-lived test token, synthetic
fixtures and a new verified numeric-loopback database, cleans processes and
removes that database at close. Optional command (installed dependencies and
local PG with CREATE DATABASE required):

```
TEST_DATABASE_URL=postgres://LOCAL_USER@127.0.0.1:55432/postgres?sslmode=disable   python3 scripts/test-recovery-browser.py --artifacts /tmp/recovery-pixels
```

Normal CI explicitly SKIPS this browser test unless TEST_RECOVERY_BROWSER=1.
This proves selected real component/API/SQL behavior, not full application
startup, production HTTPS/proxy, certificate approval, CA, broker, Windows,
physical device or owner-PC acceptance. Existing component-lifetime guards are
not durable across tabs/remount/page reload. No production code, schema/catalog,
workflow, exact93 guard or updater behavior changes. Joint server/fresh Windows
installer handoff and owner readiness remain open. Fixed hashes, results and
limits: docs/validation/browser-committed-response-recovery-local.json. Previous
accepted c903f6a normal CI44902061181 is separate from this tip's remote gate.


#### Same-tab attempt locks through reload and remount

The source/pairing one-attempt UI lock now survives ordinary same-tab page
navigation/remount using a versioned sessionStorage journal. It stores IDs only,
under a SHA256 current-token scoped key, never the bearer, fingerprint/key data
or request body. Before an explicit POST the journal is reread, written and read
back synchronously. Missing credential/crypto, corrupt data/version/IDs, quota,
silent retention failure or changed sign-in token blocks that write. Read-only
GET inspection remains available with a visible failure warning. No automatic
write retry, reset/retry button or storage-clearing instruction was introduced.

An uncertain source attempt cannot be unlocked by a saved-row GET or a missing
latest50 result. Only an explicit successful source POST receipt with matching
gateway and valid session UUID releases the source's persistent lock. The current
component still blocks repeats and keeps a confirmed Continue link if navigation
fails. This preserves later legitimate source starts after known success, rather
than locking a gateway for the rest of the sign-in. A mismatched receipt remains
uncertain and locked. Pairing attempts, including successful ones, stay locked
per request ID. An observed pending/issued/revoked state is not confirmation of a
lost decision response and cannot allow an opposite or repeated decision.

This is a conservative same-tab/current-token safety lock, NOT server authority,
server deduplication or protection across tabs/devices/new login/browser storage
loss. The UI says not to close the tab, clear storage or sign in again to retry,
and to keep the edge stopped and ask for help. Browser storage is not a secure
secret store and no secret was added to it. A failure before POST may conservatively
leave a lock with no request sent; the UI does not turn that into retry permission.

The21 component cases first produce11 failures and10 passes on the accepted
19ad065 components; the28 focused helper/component cases pass in the final full
71files429tests61.65s suite. TypeScript/Vite build and production npm audit0 pass.
An initial native-digest unit fixture did not await its event-loop completion,
6failed4passed; that attempt is unaccepted and deterministic digest fixtures
precede all accepted runs. jsdom explicitly cannot navigate to another document;
the successful receipt/confirmed link and subsequent source eligibility are
component-tested, not claimed as real navigation proof for that success branch.

Actual Chromium/React/api-client/authenticatedHTTP/freshPG lost-response proof
now performs real same-tab navigation after committed source201 and pending
revoke200 responses were discarded. The source action stays disabled and exact
saved session href is recovered; revoked pairing observation retains the unknown
decision caveat after remount. Corrupt source history permits GET inspection but
disables the source write. Exactly TWO POSTs remain,2sessions/1gateway/0claims/
2audits/1sourceidempotency and original fingerprint unchanged. Optional local
race6.124s and THREE final repeated race runs12.534s pass. Actual desktop/mobile
pixels, complete action area and corruption warning were inspected1200/390px,
without horizontal overflow. Pending pairing after remount is a component test;
the actual committed DB row is revoked, not a fabricated pending server response.

Normal CI still SKIPS this optional browser branch absent TEST_RECOVERY_BROWSER=1.
No production server, schema/catalog, exact93 guard, updater/default or workflow
change. No CA/certificate approval, broker/device, full production startup/proxy,
Windows or owner-PC proof. Joint fresh installer handoff and owner readiness
remain open. Fixed hashes/results/limits: docs/validation/tab-attempt-locks-local.json.
Prior accepted19ad065 normalCI44922845930 is separate from this tip's remote gate.


#### Apply publication uncertainty: fail-closed server quarantine

A reproduced existing Apply defect blocks owner readiness: when a synthetic
publisher records acceptance then reports acknowledgement loss, the old API
marks the row failed/broker-unreachable. A second explicit POST publishes another
signed source reload. Baseline first502/GETfailed/second502/publisher2 is preserved
in the local validation manifest. A test hook's acceptance alone is not real
broker delivery proof. The isolated reviewed repair is not owner activation.

Admission now locks the gateway row transactionally, checks database errors,
checks existing open requests and version allocation, and commits one sent row
with a publication-unconfirmed marker BEFORE calling the publisher once. Broker
I/O happens after the transaction ends. An error leaves the durable marker rather
than labelling the send failed. GET and POST time expiry exclude this marker.
A new API instance and a one-day-old marker still refuse another Apply. SQL/commit
failure cannot authorize publish; failure clearing metadata after publication
retains quarantine. No automatic retry or reset was added. A gateway receipt that
races the broker return is not overwritten. Existing gateway-scoped sent->applied|
rejected and applied->confirmed|rolled_back transitions can resolve the marker.
The list returns publication_unconfirmed metadata; the UI disables comparison
and Apply and distinguishes unknown publication from confirmed send/failure.
Server metadata is labelled Saved request detail, not a gateway response.

Eight new backend leaf checks plus the existing config-push case pass THREE race
repeats2.273s. Full local API37.158s, vet/build PASS. Full web71files431tests61.81s,
TypeScript/Vite build and production npm audit0 PASS. Actual Chromium real React,
api-client, HTTP auth/tracked-session middleware and freshPG/all93 proof records
one synthetic acceptance, discarded Apply HTTP502 response, actual navigation
and GET of a one-day-old marker with complete disabled controls/caveat at desktop
1200px/mobile390px;7.913s race and THREE16.623s pass. The browser fixture has no
broker/device; its earlier source201 and pending-revoke200 lost-response proof
remains, so exactly THREE POST paths are observed, one per explicit action.

Separate actual certificate-required loopback Mosquitto/compiled edge/compiled
ingest proof publishes one signed Apply and receives a REAL broker QoS1
acknowledgement, then injects a synthetic API-layer acknowledgement-loss error.
Actual edge applied/confirmed receipts reach PG through ingest, remove the
uncertainty marker, and a measured synthetic TCP meter reading arrives with
identity retained. One publication/one row/no resend, race3.382s; THREE final
repeats8.302s. This is NOT a genuine dropped MQTT acknowledgement or physical
meter proof. The existing mTLS CI suite now calls this variant without workflow
changes. Normal local API skips binary-gated transport and normal CI skips the
optional Chromium branch unless explicitly opted in.

Initial local reused-database fixture rows caused409/zero calls; cleanup now
uses noncancelled context and clears its own synthetic rows. Initial three
compiled repeats failed0.807s on an existing synthetic profile BEFORE Apply;
the new uncertainty variant now uses a unique synthetic tenant per invocation.
Those failures are unaccepted. One combined120s command expired while web tests
continued; complete431pass68.61s was read later, then superseded by final431pass
61.81s after the UI control/detail correction. No test timeout is a product pass.

RELEASE BLOCKER: schema compatibility does not make old binaries safe. Running
the OLD handler on a preseeded one-day-old new quarantine row explicitly yields
GETexpired/nextPOST202/publisher1. Old/mixed API writers or rollback can erase the
marker and rearm a send. No old-image/new-image rollback/update route is accepted,
and existing exact93 updater guards remain unchanged. Legacy rows already marked
failed are NOT repaired retroactively. A request with no gateway receipt may stay
quarantined indefinitely; a safe operator recovery UI and authority remain open.
Normally acknowledged sent rows keep the old15minute expiry behavior. This slice
does not solve lost HTTP response after known publication success, all receipt
loss/crash windows, or general Apply recovery. No CA, ACL, identity, schema/catalog,
activation default, Windows, hardware, owner environment or joint installer
handoff acceptance. Fixed hashes/results/limits are in
 docs/validation/apply-publication-quarantine-local.json. Prior0574e75 accepted
normalCI44945064107 does not establish this new tip's acceptance or owner Apply safety.


#### Apply HTTP-response uncertainty: same-tab journal

A separate client gap remains after the publication-unknown repair: a known
successful publication can have its HTTP202 response lost. The old component's
in-memory lock disappears on navigation, and normal server expiry then permits
another Apply. Ten new checks fail against the aaa2893 component while sixteen
prior checks pass. This review adds an Apply-kind journal using the existing
ID-only token-SHA256 sessionStorage mechanism. It synchronously persists and
readback-verifies the gateway ID BEFORE POST, refuses corrupt/unavailable/quota/
session-changed storage, and restores the uncertain attempt on remount. No bearer,
payload, keys, fingerprints or device settings are stored. Only a directly
validated Apply POST response can release that gateway's persistent lock; no GET
observation, even missing/expired/confirmed, does so. Late responses from a
previous gateway cannot replace current gateway state or release another lock.
The current component remains one-attempt after a matched response. Source and
pairing journal behavior is preserved and cross-kind releases are refused.

Local34focused helper/component tests and full71files442tests53.60s/build/npm0
PASS. Fresh disposable PostgreSQL full API32.805s/vet/build PASS. Initial API
34.237s mistakenly reused populated h144 scratchDB, failed duplicate profile/
report fixtures and stale escalation state, UNACCEPTED; fresh run supersedes it.
Initial two component checks used native digest completion not awaited by act;
like existing setup tests their async digest mock is now deterministic createHash,
while actual-browser validation still uses real native WebCrypto.

Optional real Chromium/React/api-client/Vite/authenticated HTTP/tracked session/
new PostgreSQL/all93 proof now has TWO modes. First, the existing synthetic
publisher accepts then errors and the real handler502 response is dropped;
one-day server quarantine and same-tab lock survive real navigation. Second,
the synthetic publisher returns success, real handler202 response is dropped,
and a one-day row actually expires via the existing GET handler; navigation
still leaves complete review/Apply controls blocked by the retained tab lock.
Exactly one Apply POST and one SYNTHETIC publisher acceptance per mode. Existing
source201 and pending-pairing-revoke200 lost-response proof and identity/session
counts remain in both. One two-mode race15.101s, THREE final two-mode race41.438s
PASS. Final desktop1200/mobile390 screenshots inspected, complete readable
controls/caveats and no horizontal overflow. Metadata is Saved request detail,
not falsely attributed to a gateway response. NormalCI still skips optional
browser proof absent explicit opt-in. No browser mock acceptance is real broker
delivery proof; separate prior compiled mTLS evidence remains distinct.

This guard covers only the same tab and EXACT current token, not other tabs,
devices, newlogin or browser storage loss. UI explicitly says not to close the
tab, clear storage, sign in again or create another gateway to retry. Unknown
attempts stay blocked even with matching terminal history, with no invented
operator-clear/retry workflow. No backend/schema/catalog/workflow/exact93/updater/
identity/activation changes. Existing fifteen-minute known-publication expiry
and old-binary/mixed-writer marker expiry/rearm remain open RELEASE BLOCKERS,
as do legacy failed requests and old/new-image rollback/restore compatibility.
No owner deployment, joint Windows installer or hardware acceptance. Manifest:
docs/validation/apply-tab-attempt-local.json. New normalCI acceptance is separate
from prior aaa2893/44965664403 acceptance and from local evidence.


#### Genuine broker PUBACK loss: OPEN automatic resend gap

The prior compiled Apply proof received a real broker acknowledgement and THEN
injected a synthetic API error. A separate actual transport fault now exposes
an OPEN production-library resend gap. The test opens a real verified mTLS
connection to certificate-required loopback Mosquitto with generated CN ACLs.
A test-only net.Conn at the decrypted boundary consumes exactly ONE genuine
broker PUBACK before Paho sees it, closes that connection, and permits the
production mqttconfig AutoReconnect=true behavior. Exactly ONE production
opsPublish invocation, nil test hook, calls the actual publishMQTTRetained/
Paho QoS1 Publish/token.Wait path. A synthetic read-only gateway subscriber
receives the identical payload TWICE over TWO verified API mTLS connections.
The original production call eventually returns nil after library reconnect.
There is no second application Publish call or injected return error. A green
characterization reproduces an OPEN safety gap, not one-attempt acceptance.

A second isolated comparison sets AutoReconnect=false ONLY on this test client,
leaving the production option builder unchanged. With the same real PUBACK loss,
ONE verified connection/ONE observer delivery and a non-nil production publisher
return are observed, with no library reconnect/resend. That candidate has not
been integrated into any handler, durable receipt or operator recovery workflow.
No production connection/retry/default/timeout policy is selected by this test.
The shared MQTT client has other callers and token.Wait has no application
context/deadline; those cases need grounding before a production one-attempt
connection policy change. This test does not establish total hang duration.

First actual gap race7.398s, both-case THREE race repeats20.299s including the
existing mixed pipeline PASS. FreshPG full normalAPI34.191s/vet/build PASS. Full
mTLS pipeline race19.894s PASS, with new gap0.15s/candidate0.10s, compiled signed
source/portable template and prior synthetic API acknowledgement-loss2.31s
also passing. No executor/device subscribes to the fault-test topic. This proves
duplicate TRANSPORT delivery, not physical double execution, Apply handler or
edge duplicate suppression, durable receipt handling, or permission to retry.

One-attempt HTTP admission and same-tab journals therefore do NOT establish
one-attempt external effects under actual MQTT reconnect. The old/mixed API
marker expiry/rearm, normal known-publication expiry, legacy failed rows and
old/new image/update/restore/rollback release blockers remain. Production
code/defaults, handler, GUI, identity, ACL generator, schema/catalog, workflows,
exact93 updater guards and owner environment are unchanged. No new activation,
merge/release, physical writes or joint installer acceptance. Full fixed hashes
and limits: docs/validation/mqtt-puback-loss-open-gap-local.json. Exact new remote
CI remains separate from prior ddef8cd/44983704551 review acceptance.

#### Isolated Apply connection candidate, not activated

The default shared MQTT publisher still has the genuine PUBACK-loss resend gap
above. A separate compiled candidate now owns one ephemeral direct TCP/TLS
connection and one non-retained QoS1 Publish. It is NOT called by production
pushGatewayConfig, opsPublish or a feature flag. Only isolated tests select it
through the existing publisher hook. Shared scan/test/manifest/gateway MQTT
clients, reconnect defaults and updater exact93 guards are untouched.

The candidate copies validated MQTT options, uses a unique client ID, disables
reconnect and connect retries, requests a clean session and explicitly pins MQTT
3.1.1 to avoid Paho's implicit protocol-fallback connection. Its direct dial and
TLS handshake honor context/timeout, the MQTT handshake and write have finite
deadlines, and publication acknowledgement has its own finite wait. Connect
cancellation can wait for the finite CONNACK phase. Socket ownership is closed
synchronously at return because Paho Disconnect(0) alone returns before cleanup.
Already-sent bytes may still arrive after return. Any error/timeout is UNKNOWN,
not proof of non-delivery or permission to retry. ACK means publication only.
The wrapper currently uses a five-second connect phase plus five-second publish
phase, not a single five-second total budget or an operating-system SLA. Test
connection callbacks are trusted fault seams, not a production extension API.

Real verified-mTLS fault tests send the actual handler's signed envelope to a
read-only synthetic observer, without an edge executor or physical device. Both
real PUBACK consumed/connection dropped and real PUBACK consumed/socket left
open produce ONE observer delivery/ONE connection, handler 502 and durable
publication_unconfirmed state. After ageing the row one day, a new API instance
GET preserves the sent/unknown state and POST returns 409 without a second
publisher invocation. This is real transport delivery with actual HTTP/SQL
quarantine, not fake publisher acceptance, gateway application, edge receipts,
physical-effect deduplication, cross-version compatibility or recovery authority.
The normal candidate path also uses the real environment option builder and
direct verified TLS with no injected connector: broker ACK/one observer delivery
passes, and a wrong broker hostname is rejected before publication.

Ten race repeats of deterministic local protocol peers cover ACK, withheld-ACK
timeout, cancellation before CONNACK and after delivery, rejected CONNACK without
protocol fallback, invalid/pre-cancelled zero-connect admission, shared-option
nonmutation and socket closure. A stalled real TLS handshake is bounded and
closed. These peers supplement, not replace, actual mTLS. Candidate and baseline
fault cases THREE race repeats23.781s passed. Final full mTLS race21.145s includes
the existing compiled source/portable-template/ingest paths. FreshPG normal
API33.056s/vet/build and protocol TEN race3.240s pass; exact new CI is separate.

Prospective direct TCP/TLS-only and MQTT3.1.1 policy is NOT yet an accepted
production compatibility decision: environment proxy and fallback behavior would
change if activated. Do not wire it into the default path without that review
and explicit activation authority. The original shared-publisher resend, old/
mixed API marker expiry/rearm, normal known-publication expiry, legacy failed
rows and old/new-image update/restore/rollback remain RELEASE BLOCKERS. No GUI,
identity, ACL generator, schema/catalog, workflow or owner environment change.
No merge/release, owner deployment, joint Windows/hardware/UAC/reboot acceptance
or completion notice. Manifest: docs/validation/apply-one-connection-candidate-local.json.

#### Isolated database Apply guard, not adopted

An experimental SQL artifact in server/internal/applyadmission/candidate.sql is
NOT a migration and is not loaded by startup, an API route, flag or updater.
Only tests install it, into a disposable private schema containing a copy of
the existing config-push table. Public product table definitions and migration
ledger93 are unchanged. It is one atomic DO statement, with a table writer fence before
preflight. Legacy failed/expired history or multiple open attempts cause refusal,
not guessed reconciliation or automatic reclassification. A deliberately
colliding DDL function tests rollback of a preceding index creation, including
an autocommit caller. An actual PostgreSQL writer lock wait followed by commit
and refusal of a late legacy write checks the SQL adoption fence. That fence
does NOT stop in-flight MQTT publications, retries or gateway execution.

The candidate partial unique index permits one sent/applied attempt per tenant/
gateway independent of an API count/check race. Its trigger preserves the
original sent row/detail/timestamp when older SQL tries to mark it failed or
expired, refuses deletion of unresolved rows and mutation of identity/approved
content, and allows existing sent->applied|rejected and applied->confirmed|
rolled_back predecessor transitions. Terminal rows cannot be reset. These are
state-transition checks, NOT authentication of a gateway receipt. SQL fixtures
must never be described as verified receipts. Twelve concurrent distinct-version
inserts yield one open winner; another gateway is independent. Ordinary SQL
roles that can drop/disable guards or truncate a table are not constrained by
this experiment. It is not a database-administrator security boundary.

Current handler and historical pre-quarantine handler SOURCE each pass THREE
race repeats in separate source trees. The historical file is byte-matched to
GitHub0574e75; only that handler file is substituted on the fixed6c482ab tree,
plus a test-only constant so the current tests compile. This is NOT execution
of a historical container, complete old binary/image, updater, restore or owner
migration. Fake-publisher tests preserve day-old attempts after success or error,
fresh pool/API GET sent and POST409; those tests prove no real delivery.

A separate real-mTLS test combines this private-schema SQL guard with the
unwired one-connection publisher candidate through the existing test hook.
Actual handler202 follows broker ACK and ONE signed envelope reaches a read-only
observer. After one-day ageing and a new pool/API, GET remains sent and POST409
leaves ONE publisher invocation/delivery. THREE repeats pass with current and
historical handler source. There is no edge executor, actual gateway receipt or
physical application in this test. Existing true PUBACK-loss and socket-left-open
unknown-quarantine cases remain separate and passing in the full mTLS pipeline.

Both handler sources also deliberately reproduce the OPEN known-publication
expiry/rearm baseline when this guard is absent OR removed after acceptance:
GET expires the old row and another POST gets a second fake acceptance. Both
still report ledger93. A guard-less restore or rollback can therefore rearm an
attempt immediately. Schema count alone is not guard presence or compatibility
acceptance. Legacy adoption, deployed privileges, in-flight effect quiescence,
old/new full image/update/restore/rollback and operator UX remain RELEASE
BLOCKERS. Older handler error wording can still mislead even when SQL blocks
rearm. The production shared publisher's automatic MQTT resend is NOT fixed.
No guard installation/default activation, migration, GUI/identity/ACL generator,
workflow/catalog/exact93/updater or owner environment change is authorized here.
No merge/release, joint Windows/hardware/UAC/reboot or completion acceptance.
Fixed source hashes, results and limits: docs/validation/apply-admission-guard-candidate-local.json.

#### Isolated Apply archive/restore evidence, still not rollout acceptance

The opt-in TestIntegrationApplyGuardArchiveCandidate uses actual matching
PostgreSQL archive clients, disposable private schemas and newly created
restore databases. Set TEST_PG_ARCHIVE_TOOLS=1 with TEST_DATABASE_URL only on a
disposable acceptance database. It does not run product backup/restore scripts,
install a default guard, change updater behavior, or touch an owner database.
Normal CI does not opt in, so ordinary green CI is NOT archive acceptance.

Both schema-scoped and full-database custom-format archives taken AFTER a
synthetic known or unknown publication restore the exact attempt row, function,
enabled trigger and valid unique-index definitions. Fresh pool/API GET remains
sent and POST409 leaves one FAKE publisher acceptance. Restored unresolved
row deletion, approved-content mutation and a second open insert are refused.
Migration ledger remains93. THREE race repeats pass locally for current and
historical handler SOURCE; that historical tree still substitutes only the
old handler file, not a full old binary/image. No actual broker delivery,
gateway receipt, executor or physical effect is established by these tests.

Restoring an earlier valid snapshot is a separate OPEN hazard even WITH an
intact guard. Actual pre-publication schema and full-database snapshots restore
without the later attempt. A subsequent POST then invokes the fake publisher a
second time. Pre-unknown schema snapshot recovery also loses the uncertainty
marker and invokes it again. Archive integrity, catalog equality and ledger93
cannot prove that no external effect happened after the snapshot. In-flight
quiescence and retention/reconciliation of post-snapshot effects remain open.

A deliberately incomplete table-only archive passes archive listing, but does
not include its trigger function dependency. Atomic single-transaction restore
refuses and leaves no table. A deliberately non-atomic restore returns an
error yet leaves the row and unique index without the function/trigger; the
known-publication row then expires and another fake acceptance occurs. This
is a negative control, NOT the existing full-database backup command. Never
count readable archive listing or partial restoration as restored acceptance.
The tests assert the actual catalog difference, not just a failure string.

Existing backup.sh uses full-database pg_dump -Fc. Existing restore.sh exits on
restore errors but is not single-transaction; legacy upgrade.sh rollback uses
neither exit-on-error nor single-transaction and can restart after partial
restore. These are source findings, not new native script/image acceptance.
Secure upgrade remains blocked by its existing selection guard. No rollback
policy was changed. Full old/new images, matching deployed PostgreSQL version,
real script execution, deployment privileges, in-flight MQTT quiescence,
post-snapshot effect recovery and operator UX remain RELEASE BLOCKERS.
Evidence: docs/validation/apply-archive-restore-candidate-local.json.

#### Complete API executable restore characterization, not full-image acceptance

The separate opt-in scripts/test-apply-full-api-namespace.py executes complete
API binaries built from fixed historical0574e75 and accepted70d5f9f source trees.
Neither binary substitutes a handler or adds a hook. The historical/current
migration directories match byte-for-byte. THREE local repeats cover old->new
and new->old sequential process replacement against disposable PostgreSQL14.24
databases. The script requires a network namespace containing only loopback,
uses a synthetic local broker and synthetic session/signing inputs, and strips
inherited owner service endpoints, proxy and authentication settings. PostgreSQL
is reached over a local Unix socket. No external network is attached.

Each direction includes three actual-delivery controls. Without the guard, an
initial POST202 reaches the broker observer, the first process is stopped after
ageing the attempt, and the other binary GET expires it; a new POST202 produces
a second distinct push delivery. With an experimental guard and post-attempt
full-database snapshot restored into a new database, the enabled trigger,
function, valid unique index and exact attempt row survive. The other binary
GET stays sent, POST409 and the observer sees one delivery. This is real broker
publication and normal ACK handling, not a fake publisher. No gateway executor,
authenticated gateway receipt or physical application is part of the test.

Both directions also restore a full-database snapshot taken BEFORE the first
publication. The guard catalog survives and ledger93 is unchanged, but the later
attempt is absent. The other binary accepts another POST202 and the observer
receives a second distinct push. This OPEN stale-snapshot hazard therefore has
actual broker-delivery evidence, not only an injected publisher counter.

The broker is plaintext only inside the loopback-only namespace. This is not
new mTLS acceptance, simultaneous mixed-version writers, a real container image,
Docker runtime, native product backup/restore scripts, updater or owner rollout
acceptance. Production shared MQTT auto-resend after lost PUBACK is unchanged.
The test deliberately restores only its generated databases; it does not alter
existing update/rollback policy. All generated databases/processes are cleaned
up, and structured per-repeat results and API/broker logs are retained locally.
Evidence: docs/validation/apply-full-api-namespace-local.json. All prior release
blockers and activation restrictions remain in force.

#### Actual archive scripts with real PostgreSQL, container launcher adapted

TEST_PRODUCT_ARCHIVE_SCRIPTS=1 on the isolated namespace characterization now
copies the actual unchanged backup.sh and restore.sh into a disposable fixture
and executes them. A strict test-only docker launcher accepts only the expected
Compose exec postgres pg_dump/pg_restore/psql shape and invokes real matching
PostgreSQL14.24 clients through the local Unix socket. No archive output, SQL,
checksum, gzip stream or restore result is faked. This is NOT Docker, the secure
deployment selector, an actual container/image, upgrade.sh or owner acceptance.
It exercises the legacy Compose dispatch branch only. Both product script
source hashes are recorded with each result. Product scripts are not edited.

THREE repeats again cover all six old->new/new->old executable cases. Actual
product backup, file-bound checksum sidecar, archive listing and restore pass
for each generated archive. Post-attempt backups preserve the exact row and
checked guard catalog: the other binary GET stays sent, POST409 and one actual
broker delivery. Pre-attempt backups restore an intact guard but lose the later
attempt: the other binary POST202 produces a second distinct broker delivery.
This OPEN stale-snapshot hazard therefore reproduces through the actual archive
scripts as well as direct PostgreSQL archive commands. Ledger remains93.

For all four archives per repeat, appended corrupt bytes with the original
trusted checksum and correct damaged filename are refused BEFORE any adapter
invocation, including archive listing. The check uses the actual script exit,
checksum failure and unchanged launcher-call log. This is integrity refusal,
not proof that a valid older snapshot covers later external effects. A trusted
checksum cannot provide that recovery guarantee. All generated databases and
API/broker processes are cleaned up; per-case script/API/broker logs retained.
Manifest: docs/validation/apply-product-archive-scripts-local.json. No default
activation, migration, updater policy, release or owner environment changed.

#### Integrated internal Apply safety policy, disabled in product constructors

An acceptance-only server policy now joins the existing handler admission path,
exact SQL guard verification and one-connection publisher. No production server
constructor, environment option, API route or menu enables it. Its zero value
preserves existing behavior. No SQL installation or migration is added.

Before an attempt is inserted, the candidate rejects replica trigger-bypass
sessions, locks the table in its transaction
and checks the exact embedded PL/pgSQL function body, enabled INSERT/UPDATE/DELETE
trigger binding/type and valid unique tenant/gateway index with the reviewed
sent/applied predicate. Missing or changed protection returns503 before an
attempt or publication. This is not a defense against a database administrator,
function replacement after inspection, or post-snapshot history loss.

With the internal policy selected, the handler uses the bounded direct publisher
instead of the shared reconnecting MQTT client. Existing precommit unknown state
and SQL guard preserve ambiguous outcomes. THREE race repeats cover ACK and
connection loss after publication with no publisher hook: one connection and
publication, retained sent state after ageing and next POST409. Altered function,
disabled trigger, missing index and changed predicate fail closed with no
publication. THREE actual verified-mTLS repeats exercise the integrated handler
WITHOUT a publisher hook, broker ACK, one signed-field observer delivery and
fresh-pool GETsent/POST409. No executor/physical application is established.

The safe software-rollback direction retains the current database. THREE
complete fixed-binary repeats old->new and new->old with the guard and retained
database keep GETsent/POST409 and one actual broker delivery. This closes that
specific no-rewind executable behavior, not full-image/updater acceptance.
Actual pre-attempt restore controls still reproduce the OPEN history-loss gap.
Arbitrary backup recovery must remain quarantined until external effects can
be reconciled; no automatic retry/operator-clear or database rewind is added.
Production defaults, bounded transport compatibility, adoption, full images,
operator recovery, Windows/hardware and owner activation remain unaccepted.
Manifest: docs/validation/apply-integrated-policy-local.json.

#### Retained external Apply fence, local integration not recovery acceptance

The disabled internal policy additionally requires a retained external attempt
fence. No product constructor, environment, route or menu opens or provisions
this directory. It must already be an absolute private0700 directory without
symlink redirection, retained independently of database restoration. A missing
location fails closed, never creates a new empty journal. Gateway-scoped intent
creation uses exclusive0600 files, file sync and directory sync BEFORE database
commit or broker I/O. Failure/uncertainty leaves quarantine; it never deletes
or retries the intent. Only tenant/gateway/attempt/digest/time are recorded,
not approved source configuration or credentials. One shared local filesystem
is required; independent directories/NFS semantics are not accepted here.

Actual pre-attempt full-database restore tests for known and unknown outcomes
reopen this retained fence, find empty restored attempt history, and refuse the
next POST409 with one FAKE publisher acceptance. THREE race repeats8.339s pass.
Updated integrated verified-mTLS no-hook THREE19.662s retains one publication.
Sixteen concurrent claims produce one winner; reopening, process exit after
claim, partial intent and missing/redirected directory cannot rearm. THREE
fence race repeats4.082s pass. A deferred PostgreSQL constraint trigger fails
at COMMIT after fence sync: no publisher invocation occurs and the next POST
remains quarantined even after removing the synthetic fault, with zero rows.
Full policy THREErace3.721s includes that boundary. These are local tests, not
new remote CI acceptance or a power-loss/filesystem durability certification.

This is deliberately safe quarantine, NOT complete recovery UX. There is no
clear operation or automatic retry. The current fence blocks later Apply even
after a terminal gateway receipt; durable authenticated resolution remains to
be implemented and accepted before activation. Restoring or losing BOTH fence
and database history can still rearm, so independently retained storage and
recovery admission are deployment gates. Administrator directory replacement,
mount lifecycle, permissions/ownership, multiple replicas, image/update and
operator reconciliation remain unaccepted. Existing production default path
and SQL catalog remain unchanged. No owner deployment or activation occurred.
Manifest: docs/validation/apply-retained-fence-local.json.

Read-only recovery visibility now consults the independently retained fence:
missing storage returns503, an occupied fence adds recovery_quarantined=true
to observed history, or returns an explicit quarantined safety observation
without inventing a receipt when DB history is empty. This never creates or
clears a claim. The Apply UI blocks review/send for that flag even after a
terminal response, explains that delivery/failure is unproved, and says not to
delete storage. The default-off wire response remains unchanged. Unit/race
coverage includes empty, occupied, partial and missing storage; API coverage
includes rejected receipts, default-off compatibility and actual stale fullDB
restore. SourceApply31tests pass, including terminal/missing recovery status
and remount. Local synthetic desktop/mobile pixels inspected, full action and
quarantine instructions visible, no horizontal overflow, no POST issued. No
physical gateway, owner recovery or complete recovery workflow is implied.

#### Append-only terminal progression, subsequent local revision

Supersedes the permanent per-gateway block above ONLY for an exact matched
terminal receipt. Retained intent is now an immutable versioned chain (format2),
not a deleted/reset lock: prior attempt ID, digest, tenant, gateway and version
must match the newest DB row and its confirmed/rejected/rolled_back state under
the admission transaction. A NEW reviewed request appends and syncs a new intent
before commit/publication. Sent/applied/expired/missing/mismatched rows cannot
advance. Each append has exclusive creation; uncertain write/commit quarantines
that new generation. No clear, resend or automatic retry exists. Format1
checkpoint records fail closed; there was no product deployment to migrate.

Local THREErace append contenders produce one winner; stale heads, partial files,
missing predecessors and terminal row identity/digest/version mismatch refuse.
Matching synthetic terminal states each permit a new request. Losing that newer
row while retaining the older terminal row still returns quarantine and409.
Actual full-DB archive/restore additionally snapshots the first rejected row,
creates a second unresolved attempt, restores that terminal snapshot and reopens
the retained chain: GET shows the old receipt WITH quarantine; POST409, exactly
two prior FAKE acceptances and no third. Combined policy+three actual restore
cases THREErace14.606s pass; final added mismatch-policy THREErace5.219s pass.
Real verified-mTLS no-hook regression THREE18.705s passes (one observed signed
publication per fixture), NOT a physical terminal execution or owner deployment.
An initial mTLS invocation lacked required binary env and skipped; it is not
counted as proof. Complete fresh API and final verification recorded in manifest.

Storage loss/rollback of BOTH histories, administrator replacement, mount binding,
replica orchestration and native image/updater adoption remain unaccepted. The
chain must be retained outside DB restore and old writers fenced before any
activation. No migration93/update/backup/restore script changed. No product
constructor provisions or enables this candidate. Terminal DB receipts use the
existing gateway-topic-ingest boundary, not a new cryptographic proof. These
local tests do not accept that boundary for an owner or physical device.

The integrated policy's actual verified-mTLS fixture now starts compiled ingest
against its disposable schema. A generated gateway identity publishes synthetic
applied then confirmed receipts through the broker's production topic ACL and
real ingest handler. Only after the matching terminal DB receipt does a new
HTTP request append version2 and produce one distinct signed observer delivery;
a third POST is409 while version2 is unresolved. THREErace result and exact
binary hash are in the progression manifest. This advances prior SQL-only
receipt evidence but still simulates gateway responses, not physical execution.

#### Independently bound retained store, local revision

The integrated disabled policy now requires OpenBoundFence with a separately
supplied expected random store identity; an unbound directory handle cannot
admit Apply or claim safe status. Explicit offline ProvisionFence refuses a
nonempty store, exclusively writes/syncs its identity and syncs the directory.
No startup/menu/route provisions it and no owner store was created. Reopen must
match the independent expected ID, never learn a replacement ID from the store.

Directory operations use Go1.26 os.Root handles pinned to the original directory,
and compare os.SameFile before access/after a claim. Renaming/replacing a live
path cannot redirect an intent into the empty replacement. Private records are
bounded and reject symlinks, wrong permissions and opened-file identity changes.
Tests replace the directory, reopen with a missing/different marker, reinitialize
an occupied store, and demonstrate a pinned root writes only to the moved
original. Actual fullDB restore tests reopen against their original expected ID.

This is NOT administrator tamper-proof storage or redundant history. Copying or
rolling back the store AND its identity, deleting all later intents while
restoring corresponding DB history, machine/root compromise, network filesystem
semantics, multiple independently provisioned replicas and storage mount loss
remain deployment/recovery gates. Expected-ID deployment binding and operator
provisioning UI are not installed. No implicit adoption of legacy history or
format1 records exists. No production constructor or env flag enables this path.

Read-only recovery diagnostics now distinguish absent retained history, absent
DB history, older DB snapshot, mismatched request identity/content/version and
a matching but unresolved gateway response. Quarantine includes only the exact
retained request ID/version/fingerprint for administrator inspection, never
approved configuration/credentials, and is explicitly not delivery proof.
The UI explains each state and never offers clear/reset/retry. Unknown reason
codes remain blocked. Unit reason matrix and SourceApply37tests pass; actual
stale fullDB restores and policy THREErace14.661s pass. Local synthetic desktop
and mobile expanded inspection detail pixels checked; no POST/physical effect.

The disabled policy's source-readiness endpoint now checks the exact catalog,
bound retained store and newest DB/retained history before claiming server_ready.
It reports unavailable guards/storage and unresolved/missing/mismatched history
without provisioning, clearing, publishing or inventing edge opt-in/connectivity.
A matching terminal response or genuinely empty BOTH histories passes this
read-only observation. POST still independently rechecks at admission, so this
is not a publication lease. Default-off readiness shape/behavior is preserved;
config-push history is no-store too. THREErace readiness/policy6.143s covers
missing guard/store, empty, unresolved, terminal and either missing history,
role/foreign-tenant isolation and zero extra publication on reads. Deployment
activation/adoption and all earlier retained-storage limits remain unchanged.

Manual review-only image compatibility preparation now exists as an optional
workflow_dispatch input (defaultfalse), one standard ubuntu-latest job capped
at60minutes, contentsread, no credentials persisted or deployment/owner secrets.
It builds the complete fixed historical0574e75 and selected current source
images, then passes exact local image IDs to an explicitly opted-in disposable
internal Docker network with direct Linux host observation and no published
ports. Separate PG volumes cover
sequential old->new/new->old baseline and guarded retained-DB replacements,
expected status/receipt/delivery counts and ledger count93. The guarded row must
survive image replacement; initial catalog assertion checks named object presence
and enabled/valid flags, not full definition identity. No app image is implicitly pulled.

Local checks cover Python compilation, exact image-ID refusal, MQTT framing,
actual unchanged secure-selector legacy-updater refusal before file changes,
workflow syntax/defaultfalse/standard-runner/60min/read-only-permission contracts.
These are preparation, NOT an actual Docker/image result. Existing normal jobs
are unchanged. First manual run45172220571 on exact19c9f2c built both complete
images and passed all four normal jobs, but the image fixture failed before
any application/database case: internal-only Docker networks do not provide a
default gateway for publishing host ports. Cleanup passed. The fixture now uses
Linux host access to the private internal bridge directly, validates the sole
network/no gateway/no published ports, and rejects unsafe endpoint metadata in
local tests. No second egress-enabled network or product change was added.
Actual corrected execution remains required before image acceptance.
The fixture does not enable the candidate policy, execute a successful native
updater, perform concurrent mixed-image writes, prove mTLS/physical execution or
operate an owner environment. No change to migration93 or product update guards.


Corrected-network run45175443913 on9c18ea1 also built both complete images and
passed the four normal jobs, but reached no Apply case. Endpoint metadata
checks passed; the historical API exited before the final PostgreSQL TCP
listener started. The fixture had mistaken the image's temporary socket-only
initialization server for readiness. Cleanup passed. It now waits for an actual
authenticated TCP SELECT against the named fixture database before one API
start, fails immediately if the API exits, and never restarts/retries Apply.
Corrected execution and actual host-to-API reachability remain unverified.

The additional startup review checks both fixed revisions use API_PORT8000,
the same exact93 migration corpus, and the fixture's supported JWT/disabled
cache/memory OAuth/lab MQTT/fleet-signing settings. Before any Apply it now
requires an actual internal broker MQTT handshake; those readiness retries
cannot publish a configuration. TCP readiness contracts simulate refusal,
wrong SQL output, eventual success and exhaustion; dead-process checks refuse
an exited API with no automatic restart. These local contracts cannot prove
Docker endpoint behavior or replace the still-required actual image cases.


Actual run45178581694 on exact58fdeb91afa665a8860fd221ec38fc1fe7b8e3c7
passed all five jobs after full step/raw-log review. All four sequential
complete-image cases executed: old0574e75->current and current->old baseline
controls each expired/rearmed (HTTP202, two distinct signature-bearing publications),
while SQL-guarded retained-DB controls kept the exact row and catalog presence/flags (HTTP409,
one observed publication), each retaining ledger93. Actual private host-to-API
and MQTT connections, authenticated TCP SQL readiness and cleanup passed.
The earlier two failed-before-case runs remain recorded. This narrows the
fixed-image retained-DB compatibility gap, not the baseline rearm defect.
No enabled candidate/retained-store deployment, simultaneous mixed writers,
successful native updater, mTLS or hardware/owner acceptance is established.


Evidence precision correction: run45178581694 compared guarded rows exactly,
but its catalog assertion checked named function existence, enabled trigger and
valid unique index, and its ledger assertion checked count93 only. It did NOT
compare complete catalog definitions or the exact migration filename set. Those
stronger claims are withdrawn for that accepted run. A local harness revision
now validates the reviewed function body and trigger/index semantics, compares
complete before/after definitions, and compares all93 migration filenames.
Real PG14 disposable-schema transaction validation passed with22 changed or
missing semantic/definition fields rejected, then rolled back. Compile/self-test
passes. These stronger assertions have not run in actual replacement images.

The image observer also checked tenant and a nonempty signature field, not an
independent Ed25519 signature verification. Its deliveries are signature-bearing
envelopes, not cryptographically verified envelopes. Compiled-edge/mTLS tests
are separate evidence and cannot upgrade this image observer's coverage.

Consolidated assertion-to-claim audit is in
validation/apply-image-claim-audit.md. The four cases use an empty device list,
retain the same running DB during sequential API replacement, manually age the
row before its exact snapshot, and observe guarded no-extra-delivery for0.5s.
They do not restart/restore DB, verify every envelope field/signature, exercise a
device executor, or attest reproducible builds from immutable dependencies.


Local GUI readiness repair: a blocked server-readiness observation, unresolved
or quarantined history, or current status-read failure revokes the prior source
review. Recovery with the same source fingerprint requires a fresh explicit
checkbox review; the checkbox is disabled while readiness/status is unsafe.
Older failed reads cannot override a newer completed observation. No POST,
automatic retry, policy activation or update behavior is added. Two new tests
first reproduced the stale-review defect, then passed after repair. Full web
458 tests pass, including the additional stale-generation regression; build/typecheck pass;
synthetic desktop/mobile actual pixels show unchecked disabled review on unsafe
readiness and a fresh unchecked review after recovery. This is local UI evidence,
not owner hardware or image acceptance.

The local review-freshness batch also clears review when its gateway/source
identity changes. Returning to a previously reviewed gateway or source fingerprint
does not revive its prior checkbox state. Both cases were reproduced as failing
tests before repair, then passed with all 42 component tests. Synthetic browser
interaction verified both return paths with 11 GET observations and zero POST;
desktop and mobile pixels show a fresh unchecked review and disabled Apply.
These remain local observations, not deployed product acceptance.


Local next-batch retained-store preparation: a conservative read-only new-install
preflight refuses every existing Apply DB state, including terminal history,
requires the exact SQL guard and a separately bound identity-only retained store.
It never installs SQL, provisions or clears storage, changes startup or publishes.
This observation does not serialize filesystem writers or authorize adoption.
13-case acceptance, three race policy/readiness repeats4.423s, store primitive
three repeats4.123s, fresh disposable full API35.604s and vet pass. Earlier reused
DB full API failed stale/fixed-ID fixture state and is not counted as acceptance.
Deployment, legacy reconciliation, offline provisioning UX, enabled-candidate
image/end-to-end and native secure updater remain implementation/validation work.
See validation/apply-readiness-next-batch.md for autonomous versus owner-dependent
gates and the unexecuted coherent publication/validation proposal.


#### Local offline deployment binding and enabled-candidate integration

An explicit offline library operation reserves and syncs a private independent
binding file before provisioning the empty retained store. It binds an explicit
deployment ID and random expected store ID outside that store. Existing or
uncertain reservation is preserved, never overwritten, reset or automatically
retried. Startup/env/menu/CLI does not call it. Existing legacy DB reconciliation
and operator preparation UX remain unfinished. Same administrator control or
rollback of both histories/binding is not prevented; separate path is not proof
of independent physical storage or durable operator custody.

Binding tests refuse occupied/redirected/public/partial/trailing/unknown state,
wrong deployment and missing/replaced stores. Real PG disabled-candidate handler
202/one fake publication then reopened binding409 and live store replacement
fail closed. Combined policy/preflight/binding THREErace3.693s and store
THREErace4.161s pass. Fresh explicitly disposable DB full API34.434s/vet pass.

The enabled-candidate mTLS fixture now prepares and reopens the independent
binding, runs conservative empty-history preflight, sends a nonempty synthetic
source, independently checks SHA256 and Ed25519 canonical signature plus tenant,
serial, version, approver and timestamps. Actual certificate-required broker,
no publisher hook, compiled ingest synthetic applied/confirmed receipt then
permits a distinct version2 envelope; thirdPOST409. THREErace20.439s includes
the parent mixed pipeline, final candidate subcase0.38s. This is new server
object/pool/store reopen, NOT API process/container/image/native updater or
physical execution. No additional archive restore was added in this slice.
Existing image evidence remains narrower and no new dispatch was performed.
Manifest: validation/apply-deployment-binding-local.json.


Local separate-process retained binding acceptance now starts three child API
test executables with fresh pools and reopened independent deployment binding.
First POST202 sends one loopback MQTT publication, second process POST409.
Actual PostgreSQL schema archive restores pre-attempt empty history; third
process GET shows quarantine and POST409, with one total connection/publication.
THREErace11.917s pass. Fresh normal full API35.476s/store THREErace4.233s/vet pass.
This is test executable entrypoint, plaintext MQTT protocol peer and schema
archive, NOT shipped API binary/auth middleware, image, actual mTLS broker,
full DB/native updater or physical execution. Separate mTLS evidence is not
combined into a single process/restore/mTLS claim. Manifest:
validation/apply-process-binding-local.json.


Local unpublished preparation entrypoints (recovered November 25):
- apply-preparation checks explicit existing store/binding/deployment and the
  exact guarded empty-history database observation. It never provisions files,
  installs SQL or activates Apply. Output always denies activation and service
  changes. Missing/mismatched storage and private-output tests pass locally.
- setup.sh secure-update-prepare and its separate guided menu create a private
  application-only update plan from an exact existing project and already-local
  image ID. PREPARE confirms diagnostics only; Enter cancels. No pull/build/run,
  schema update or service start/stop is requested. Each Docker command has a
  15-second timeout and no automatic retry. Bundles contain resolved secrets and
  must not be shared. Existing or partial bundles are not overwritten.
- The secure-web sidecar is classified as web so selected secure installations
  can retain it unchanged during application planning. Unexpected DB access,
  privileged mode and host networking remain refused.
The November 25 environment reset erased the earlier local checkout and logs.
Source was reconstructed from recorded edits on exact published eedc125 and
revalidated: 115 tests across 16 Python suites, full stubbed-Docker/curl real PTY
suite, Go race/unit and vet pass. Fresh November 25 revalidation then passed three actual disposable PostgreSQL
14.24 race repeats (1.090s) on the recovered preparation command, including exact
guard/empty history and terminal-history refusal with unchanged row count/store.
Actual XFCE pixels were rechecked before confirmation and after cancellation.
The database fixture covers the Apply table, not a full deployed schema. No new
native Docker, image, owner, Windows or physical-source acceptance is claimed.
These are operator preparation tools, NOT the requested no-terminal GUI or a
finished secure updater. Existing secure legacy Upgrade refusal is unchanged.
No remote publication, workflow dispatch, main merge or owner activation.


Local graphical preparation caller (unpublished): `setup.sh secure-update-gui`
opens a Tk desktop window on the server, with no HTTP listener/browser bridge.
It collects the existing project, already-local candidate image ID and new plan
folder name, previews the exact request in a confirmation dialog, and requires
private-file acknowledgement. Cancel requests nothing. The background worker
uses the existing preparation/review adapter; errors are redacted and an attempt
locks this window against retry. Closing during a check is refused. This window
cannot update services, install schema, pull/build/run images or activate Apply.
Four controller tests cover invalid/existing/symlink targets, concurrent
single-attempt behavior, redaction and successful review without update authority.
Actual Tk pixels and scripted cancel/uncertain states were checked locally using
a user-local Tk dependency, not an installed product package. This is still an
operator preparation UI: project/image selection is manual, Tk is a prerequisite,
and the caller has not received real selected-deployment Docker acceptance.
The per-window lock is not a durable multi-window operation ledger. Preserve
partial plans and do not open another window to retry an uncertain operation.
A finished nontechnical GUI/updater still needs installation discovery, image
provenance/selection, reviewed maintenance, native rollback/recovery and paired
server/Windows acceptance. Existing secure legacy Upgrade refusal is unchanged.


Proposed native preparation route (local, not dispatched): ci.yml has a separate
workflow_dispatch boolean native_update_preparation, default false, enabling one
public-repository standard Ubuntu job capped at ten minutes. It runs the local
preparation contracts and a new Docker fixture through the GUI Session backend.
The fixture builds two tiny synthetic sleeping-process images, starts one unique
Compose project with a synthetic committed secure selector and HTTPS-sidecar
shape, then checks unchanged selector/config/container IDs and private plan modes.
A missing-local-image attempt must refuse without fallback; session retry refuses.
No ports, bind mounts, privileged containers, real application/database/edge or
owner files are used. This proves Docker preparation wiring only, not actual
updater execution, rollback or application compatibility. Local syntax/contracts
pass, but the native fixture has NOT run here because Docker is unavailable.
No new artifact/cache storage is configured. Publication and dispatch remain
pending a separate decision; the old workflow cannot exercise this new route.


November 25 local regression checkpoint for the preparation batch: all 63 server
packages have passing disjoint coverage on Go1.26.11, including fresh-database API
27.741s and ingestprocessing93.795s, plus server vet/build. The combined sweep
was interrupted by the command time cap. Its second API pass reused fixture
state and failed with duplicate/retained fixture rows; that result is preserved,
not counted as passing. API acceptance uses the preceding fresh-database pass.
Edge tests/vet/build and LinuxARM64/WindowsAMD64/WindowsARM64 cross-build pass.
Web build and71files/458tests pass, npm audit0. Preparation actual PG three race
repeats1.100s and119tests/17focusedPython suites/fullrealPTY pass.
This is local disjoint package coverage, not a single uninterrupted invocation
or remote CI. Opt-in native Docker, image, actual MQTT/mTLS and external-service
fixtures were not rerun in this checkpoint. Native preparation job remains
unexecuted and publication/dispatch require a separate decision.
