# Acknowledged synthetic application work

`app.data.acknowledged` adds a bounded synthetic write phase to the explicit
own-app graph path. It is not enough for `preserve-original` merely to allow
new identities: declared accepted work must survive the incident and repair.

The contract names one literal app-relative HTTP path and a declarative SQLite
fixture of 1..10 new rows. Schema/table definitions must match the seed fixture;
new identities cannot collide with original identities or each other. The
existing seed adapter must use `verification_policy: preserve-original`.
Admission reads only contained declared fixture files and records the digest.
Setup rechecks that digest before effects. This is a synthetic test endpoint
contract, not a general API/SQL adapter, migration or production write tool.

After the original healthy baseline, the controller sends each row as
`POST {table, row}` to the current controller-selected loopback app address.
The app must return 201 with exactly `{accepted: true, record: {table, row}}`.
The controller refuses redirects, external origins and response overrun. It
uses 2-second request bounds and never retries a POST. The operation is not
exposed as an agent tool. The demonstration fixture requires explicit
`ACK_WRITES: enabled`; its fixed native TCP dependency commits the parameterized
SQLite insert before acknowledgment and refuses duplicate identity insertion.

## Independent evidence and failure boundaries

Before every effect, an intent with sequence, request digest and wall time is
appended and fsynced to private `acknowledged-work.jsonl`. Each accepted reply
adds a durable acknowledged record before the next request. The result carries
counts/digest/events, not request values. The parent directory is synced too. A private `run-contract.json` durably
records config/acknowledged-work declarations, keys, counts and digests before
runtime effects, without their values. `inspect-run` reopens both that contract
and the intent/receipt journal even when no final result exists; a torn receipt
is an explicit inspection error, never an inferred acknowledgment.
An intent or receipt persistence failure, uncertain reply, false acknowledgment
or unverifiable backing data stops before fault/agent and is unscored. No
automatic replay or resume occurs, even if the first POST may have committed.
This is not an exactly-once recovery journal or complete host-crash recovery.

The controller extends its independent read-only SQLite expectation with the
accepted rows. It confirms them before injection, before agent handoff, after
repair and after the optional dependency restart. Missing or changed accepted
rows cannot pass merely because the API returns old seed data or health is OK.
Further undeclared identities remain allowed, not proved correct. This does not
grade ongoing traffic, writes during faults, isolation anomalies, replicas,
backups, external services or general transaction correctness.

`test/multiservice/ack-work-scenario.yaml` combines actual local HTTP -> native
TCP -> SQLite writes, a declared JSON config fault/repair and dependency restart.
The local native Python/LangGraph integration uses a scripted provider and fake
Docker lifecycle/volume/image replies. It covers repeated fresh deployments,
false acknowledgments, receipt-sink failure, refused repeat attempt, missing or
changed accepted rows, unrelated config changes and original-data damage.
The optional real-Docker gate is compiled only. No new actual Docker success,
external model competence, mode1 completion or SREGym parity follows.

The design was checked against SREGym's Gitea `database_recovery.py` and
`recovery_workflow.py` at 53c03e673fbddc97cd285755f9b37957f9ae6d94: those keep
application receipts and independently verify acknowledged business state.
Korix does not reproduce its issue replay, PostgreSQL, git/archive or replica
checks. The implementation is Korix's bounded synthetic contract.

## Fault-time accepted writes (opt-in)

`app.data.acknowledged.timing: after-fault` moves the bounded synthetic write
sequence after the intended symptom and original preservation constraints have
been independently confirmed, but before the agent runs. Omit `timing` to keep
existing pre-fault writes. Other timing values are rejected before execution.
Use the same field under `data.acknowledged` in an own-app onboarding profile.

This is sequential accepted work during an active fault, not continuous or
concurrent production traffic. The application's declared write endpoint must
still work during this particular incident. Every write has the same durable
intent, strict application acknowledgement, receipt and independent backing-row
check as pre-fault work; an uncertain or false acknowledgement stops the run as
unscored before agent handoff. Writes are never retried. After writes, the runner
rechecks the intended symptom, unrelated behavior, seeded rows and runtime
constraints. Accepted rows must survive agent repair and the restart probe.

Snapshot recovery and replay cannot currently combine with fault-time writes;
admission rejects the combination. Existing recovery supports pre-fault accepted
work only. This restriction avoids treating post-snapshot effects as safely
replayable without a separately designed recovery contract.

The local native joined test begins at the public own-app onboarding compiler
and exercises Python/LangGraph tool calls over actual local HTTP, TCP and SQLite.
It covers successful repair, missing accepted rows, false acknowledgements and
receipt-sink failure. Docker topology/provider responses in that test remain
simulated. This does not add actual Docker or paid model execution evidence.

The durable result retains a separate `fault_work_checkpoint` with the post-write
functional verdict, symptom presence, preservation verdict, direct data result
and selected runtime result. This is a pre-agent constraint checkpoint, not a
repair success. Early failures retain only the evidence actually collected and
never mark the checkpoint verified/passed. Dedicated controller negatives cover
cleared symptom, unrelated HTTP failure, changed/unreadable/unverified data,
changed/unreadable/unchecked runtime, and nil/unverified/failed write reports.
These are controller test doubles; the joined native success path also writes
and reopens the serialized checkpoint. It does not establish actual Docker
behavior for any new path.

## Bounded writes spanning agent repair (opt-in)

`data.acknowledged.timing: during-repair` in an own-app profile starts the
existing synthetic HTTP write contract after symptom/fault-preservation checks
and before the agent. The first request starts immediately; later rows use
`interval_ms` (100..5000, default 1000). There are still only 1..10 explicitly
declared rows, no automatic retries and no arbitrary request generator. The
write endpoint must support this particular incident. The controller snapshots
its own loopback app address at launch; recreation that invalidates that address
can make a request uncertain rather than silently selecting another destination.

The concurrent writer owns its report and never changes the backend data plan.
After agent completion the controller joins the writer, binds all intents and
receipts to the declared rows, extends the independent SQLite oracle, then
reconciles accepted data before ordinary final grading and the restart probe.
Agent actions therefore cannot race a changing expected-data fixture. On early
failure/cancellation the writer is cancelled and joined before teardown; any
uncertain request or missing evidence leaves the run unscored. Accepted receipts
with independently verified missing/changed backing rows are a scored app
failure (`accepted_rows_changed`), including false acknowledgments. A receipt
is not proof that the row was stored.

This is finite synthetic work concurrent with repair, not sustained production
load, exactly-once recovery, arbitrary transaction correctness or a guarantee
that a fast repair overlaps every write. There is no snapshot/replay combination.
Two delayed-repair test gates verify receipts at different actual Python agent
phases over local HTTP/TCP/SQLite; missing accepted rows, false acknowledgments
and sink failure are negative cases. Cancellation/join/cadence tests use local
HTTP and controller doubles. Docker lifecycle remains simulated, and the
provider remains scripted. No real Docker or paid model result is added.

Post-repair timing is now available separately: `timing: after-repair` and
`read_path: /records` require successful initial repair, a single-table typed
full-row app projection, independent backing rows and restart of the data service.
This is a fresh synthetic CRUD proof, not old receipt preservation or general
transactions. See [bounded PostgreSQL contract](postgres-compatibility.md#fresh-writes-after-repair).
