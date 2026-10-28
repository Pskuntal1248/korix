# Bounded SQLite table-loss and retained archive recovery

The shared mode1 engine now has an explicit data-loss family, not only faults
that must leave every seeded row intact. `app.data.recovery` names a seeded
nonprimary service, a separate archive volume/file and one declared fixture
table. That archive volume is mounted read-only on the app service, never shared
with other services or used for data/config. The controller helper alone writes
the archive. This is a bounded SQLite adapter, not a general backup service.

The pinned `dependency-sqlite-table-loss` v1 incident compiles to the same
`sqlite_table_loss` fault. No SQL/path/table is chosen by an agent or fault
parameter. Admission requires declared data, target/symptom, explicit restore
tool/service scope and unrelated preservation checks. No secret is read.

After baseline and any accepted synthetic writes, the engine independently
checks current backing data, confirms the dependency stopped, creates an
exclusive SQLite backup, verifies integrity and records its SHA256 durably before
deleting only the declared table. It confirms absence and restarts the dependency.
The injected loss must break the intended operation. Before agent handoff, the
controller permits exactly that table to be absent and still independently
checks integrity/schema/records of every other declared table plus config/runtime
and retained archive identity. A second unintended table loss invalidates the
scenario without blaming the agent.

Native Python `restore_sqlite_backup(service)` accepts only the permitted service.
It requires confirmed loss and retained archive digest, stops the dependency,
uses fixed SQLite backup restore and restarts it. The archive stays read-only.
Full strict data verification includes original AND acknowledged rows. Final
functional/data/config/runtime checks and dependency restart/regrade remain
independent; the pre-agent absence exception never applies at final grading.
No repair and post-restore missing/changed data fail. Broken/changed archives,
unknown ownership, helper identity or incomplete evidence never pass.

Private `run-contract.json` records value-free recovery declaration/digest before
effects. `sqlite-recovery.jsonl` records snapshot_verified, table_loss_confirmed
and restore_verified with archive digest. inspect-run reopens even incomplete
history. This is not automatic resumption or rollback; a failed write/evidence
step remains unscored and cleanup is still required. The archive is run-owned
and removed during scoped teardown, not exported as a production backup.

Fixed helpers refuse existing/repeated snapshot replacement, symlink/nonregular/
multilink/oversized files, unknown table IDs and SQLite WAL/SHM/journal sidecars.
Maximum DB/archive size is16MiB. Exclusive snapshot files and confirmed service
stop reduce races, but hostile apps/builders/host compromise are outside this
trusted local contract. No concurrent writes/online WAL recovery is supported.

Actual local tests run SQLite backup/loss/restore, Python graph, HTTP/TCP apps,
accepted writes, separate unrelated table, independent oracles and restart.
The joined path first invokes onboard CLI and uses its emitted Scenario. Negatives
cover no restore, corrupt archive, lost originals/accepted rows, unrelated loss,
wrong scope/SQL/path arguments and failed archive receipt persistence. Container,
volume, image and provider decisions remain simulated. Optional real-Docker gate
only compiles here, not evidence of actual runtime or model success.

Source basis actually inspected: SREGym Gitea database_deletion.py and recovery.py
at53c03e, including retained archive, acknowledged tail and independent oracle.
This implementation stores a full current snapshot: it does NOT reproduce
PostgreSQL physical replicas, truncated-vs-older backup selection, post-backup
journal replay, git recovery, production transactions or full upstream parity.

Opt-in [acknowledged tail replay](acknowledged-replay.md) now captures the retained
snapshot before accepted writes. It requires a separate scoped one-attempt replay
and strict original receipt binding; restore alone cannot pass final data checks.
Default full-current snapshot behavior remains unchanged.

Restore is now one attempt per run. After validating scope and the still-missing
table, the controller fsyncs `restore_intent` before stopping/restoring the
service. Only independent backing-row verification AND a durable restore receipt
make the restored state available to replay. Every failure after intent starts
latches an unscored recovery-evidence error, including a failed intent (no effect),
uncertain helper result, restart/verification failure or missing final receipt.
An agent ignoring the tool error and submitting cannot turn physical recovery
into a scored pass. Neither restore nor replay retries that uncertain attempt.
A repeated restore is refused even after a clean successful restore.

Joined full-current and stale-snapshot native tests keep submitting after injected
restore-intent, helper and restore-receipt failures. All remain unscored; stale
recovery never starts tail replay after those failures. These are actual local
Python/HTTP/TCP/SQLite tests with simulated Docker/provider, not new runtime proof.
