# Acknowledged synthetic application work

`app.data.acknowledged` adds a bounded pre-fault write phase to the explicit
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
