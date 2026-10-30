# Retained snapshot and acknowledged synthetic tail replay

Opt-in `app.data.recovery.snapshot: before-acknowledged` changes archive timing:
the controller verifies original data, stops the dependency, creates and records
the retained snapshot, then restarts it BEFORE accepted synthetic work. Existing
full-current-snapshot recovery is unchanged. No automatic replay is enabled.

After original accepted application writes are backed by durable intents/receipts
and independently checked, the same declared table-loss incident deletes the
table. Native `restore_sqlite_backup(service)` restores the older snapshot and
verifies original records. It explicitly does NOT report accepted-tail recovery.
Restore alone must fail the final combined original+accepted backing-row oracle.

Native `replay_acknowledged_work(service)` has no records/path/SQL/journal input.
It requires the explicit tool/service grant, confirmed stale restore, complete
original verified acknowledgment report, exact per-row receipt hashes/sequence/
state/time binding, intact snapshot-era data, and every original accepted identity
absent. Partially present tails are refused, not guessed or upserted. It posts
only those previously acknowledged synthetic records through the existing app
HTTP operation and requires exact accepted replies. A separate private
`acknowledged-replay.jsonl` fsyncs intent before each effect and replay receipt
before continuation; original acknowledgment history is not rewritten.

One replay attempt only. Partial/uncertain writes, sink failures and missing
backing rows are not silently retried or scored as agent/model failure. Independent
final data/functional/config/runtime and dependency restart checks still decide
success; the agent's restore/replay statement is never the oracle. Archive and
replay declarations/events remain inspectable even without a final result.

This is an explicitly authored bounded SQLite/HTTP recovery workflow. It does
not implement PostgreSQL/MySQL/replicas, arbitrary production receipt formats,
concurrent traffic, cross-run resumption, ordering across services, replay of
non-idempotent real transactions, universal journal correctness or hostile builds.
This single older snapshot is complete and digest-checked; selecting between
truncated/newer and valid/older backups is not implemented.

Source basis: inspected SREGym Gitea database_deletion.py, recovery.py and recovery
workflow distinguish retained archive state from acknowledged later issues and
grade both independently. Korix rebuilds a narrower adapter; it does not embed
upstream or reproduce the Gitea environment.

Joined local tests start at public onboard CLI, run actual HTTP/TCP/SQLite and
Python native tools, inject loss, restore and replay then restart/regrade. Negatives
include restore-only, tampered original receipt, partially present tail, corrupt
archive, partial replay/sink failure and repeat refusal. Container/volume/image
and model replies remain simulated. Real Docker gate compiles only; no new actual
Docker/model success or full mode1 completion follows.
