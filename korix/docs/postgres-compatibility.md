# Bounded PostgreSQL graph adapter

Korix now has an explicit PostgreSQL data declaration for a reviewed synthetic
own-app graph. This is a narrow adapter, not general PostgreSQL or SREGym parity.

## Contract

`app.data.postgres` selects `service`, `volume`, `mount`, `fixture` and an explicit
`verification_policy` (`exact` or `preserve-original`). The service is a
nonprimary TCP5432 leaf, image exactly `postgres:16-alpine`, no build/command,
exactly three non-secret environment entries: `POSTGRES_HOST_AUTH_METHOD=trust`,
`POSTGRES_USER=postgres`, `POSTGRES_DB=postgres`. Its only declared mount is an
exclusive writable run-owned volume at `/var/lib/postgresql/data`. No external
host, DSN, password, password-file or arbitrary SQL script is accepted.

Trust authentication is deliberately synthetic. It is confined to the existing
run-owned internal application network, not a production credential workflow.
Apps remain read-only-root. The adapter adds only a bounded noexec/nosuid/nodev
`/var/run/postgresql` tmpfs for the official entrypoint's temporary initialization
server and local socket. No writable root, host mount or extra capability is added.
The official entrypoint's default initialization path is preserved.

Fixtures explicitly use `korix/postgres-fixture-v1alpha1`. Their typed table
shape is the same bounded declarative structure as existing fixtures, but SQLite
fixture versions are rejected at the PostgreSQL entry point. INTEGER is mapped
to BIGINT; TEXT and null are supported. Primary keys are required. REAL, NUL text,
unknown fields, symlinked fixture paths and unsupported combinations are refused.
SQLite seed/backup/table-loss/replay declarations cannot be combined with this
adapter. Added rows alone with preserve-original are not ACK receipt proof.

Opt-in `data.acknowledged` now uses an explicit PostgreSQL-versioned synthetic
fixture and requires preserve-original. The existing bounded controller POST path
persists/fsyncs intent before each write and receipt after its exact201 response.
The sample app commits its INSERT with synchronous_commit=on before responding.
The direct oracle extends only after the writer joins, checks accepted rows after
repair and server restart, and never retries an uncertain POST. After-fault and
during-repair source-rebuild timings are tested. SQLite snapshot restore/replay
remains refused; this is not transaction concurrency or power-loss proof.

The selected server starts and reaches readiness before controller seed. Seed
refuses existing public tables and runs transactionally. Seed is independently
checked before a dependent app starts. Grading uses fixed local-socket `psql`
commands, not application-reported counts. Checks include selected volume labels
and live container mount, cluster system identifier, writable primary role,
fsync/full_page_writes/synchronous_commit, declared column order/types/nullability/
primary keys and original row values. Failure to observe identity/settings/mount
or direct data is unscored and latched, not healthy-by-default. Content mismatch
is a scored data failure. Restart probes use the same direct checks.

`test/multiservice/postgres-compose.yaml` and `postgres-scenario.yaml` show the
explicit local example. The API onboarding profile uses `data.postgres` with the
same declaration; the generated API contract includes it. API model execution
remains disabled. Public history excludes fixture/cluster identities and values;
private run artifacts retain seed evidence under the existing private boundary.

## Development evidence and remaining runtime evidence

The official PostgreSQL16.10 release archive was SHA256 checked and built to a
temporary prefix with no system install. Tests actually run initdb, postgres,
psql, a Python HTTP app and a Python/LangGraph agent through the shared graph
runner. Positive cases repair manifested config failure and retain data after
server restart. The same actual PostgreSQL app path now also exercises a declared
source regression, private read/edit/rebuild, confirmed candidate image and real
app process replacement, then data/restart/stability checks. Wrong source, editing
without rebuild, original data corruption and an extra candidate input fail.
The source is the fixed API service, not the PostgreSQL server or arbitrary files. Negative cases cover no repair, original row corruption/deletion,
changed server durability settings, wrong live mount, changed cluster identity
and unavailable direct evidence. Added-row policy is tested separately. Two
receipted PostgreSQL application writes span source rebuild in the during-repair
case. A false201 without INSERT is unscored before agent execution; deletion of
an accepted row after repair is a scored data failure. Passed/failed/cancelled API
runs reopen the private receipt journal and projected acknowledged-work summary.

Authenticated API tests run actual local database/app processes through
onboarding, shared execution, result/export and reopen for passed, failed and
cancelled runs. This includes both environment-repair and source-rebuild profiles;
source-repair summaries survive result/export/reopen. Container/image/network replies and API agent choices are
simulated. The separate joined graph test runs the actual Python/LangGraph native
tool loop against a scripted zero-cost provider. This proves protocol/lifecycle
behavior, not real-model repair intelligence.

No real Docker validation of this adapter has been performed. The official image
entrypoint and read-only-root/tmpfs behavior still need an authorized real-Docker
run. Local server tests are not container, replica membership, replication,
production-auth, power-loss, transaction workload or generic imported-app proof.
The image tag is resolved/pinned by the existing runtime identity path during a
run, not a promise that future tag bytes are identical.

Run the bounded native evidence with explicit local prerequisites:

```
KORIX_NATIVE_POSTGRES=/path/to/postgres16/bin \
KORIX_NATIVE_PYTHON=/path/to/pinned/python \
go test -race -count=1 ./internal/postgresdata ./internal/graphbackend ./cmd/korix -run Postgres
```

Official implementation reference inspected:
https://raw.githubusercontent.com/docker-library/postgres/master/docker-entrypoint.sh

Official source release:
https://www.postgresql.org/ftp/source/v16.10/

## Bounded table-lock incident

`dependency-postgres-lock` version1 (or custom `postgres_table_lock`) selects one
existing fixture table on the declared PG service. Incident `key` is the table;
`value` is empty. Require at least one other declared unaffected table, a scoped
`release_postgres_lock` grant, independent business symptom and preserved health.
The adapter refuses ACK-write combinations and limits agent/grade phases to90s/30s.
A fixed controller session holds ACCESS EXCLUSIVE for at most600s. It records
private fsynced intent and confirmation, including exact run application name,
PID/backend-start, table and granted lock. No agent-selected SQL or PID is exposed.

During the fault the locked table cannot truthfully be read. Public
`fault_data_verification.fault_scope` therefore reports checks of unaffected
tables and `temporarily_unobserved:1`; top-level `verified`/`passed` stay false.
Only this confirmed lock fault boundary accepts that scope. It is not full row
integrity proof. A confirmed still-held lock after repair is a scored failure;
unavailable or changed evidence is unscored. Full direct original data, runtime,
business and restart checks must pass after release. The lock contract requires
at least five complete stability samples across at least8s, checking direct
original contents and business/runtime state on every sample.

`postgres_lock_status(service)` reads only the confirmed declared holder/effect.
`release_postgres_lock(service)` reinspects volume, cluster/settings and exact
PID/backend-start before one termination attempt. Missing receipts or uncertain
termination latch failure and forbid retry. Teardown removes the run-owned app
container, including its holder; timeout also bounds the holder if the controller
is interrupted. Ordinary API results/exports omit PID, table, timestamps and row
values. Private `postgres-lock.jsonl` survives reopening success/failure/cancelled
runs. Actual local PostgreSQL/app/LangGraph tests cover release, unreleased and
wrong-target failures, row loss, five post-repair samples across8s, reacquired lock,
wrong mount and lost receipt. These still simulate Docker identities and use a
scripted provider, not a real model or real container validation.

Reference mechanism inspected, not embedded:
https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/problems/postgres_lock_contention_product_catalog.py

## Fresh writes after repair

Opt-in `data.acknowledged.timing: after-repair` with fixed primary `read_path`
(such as `/records`) runs a bounded fresh CRUD proof only after ordinary repair
checks pass. This first contract supports one declared table and an exact typed
JSON array-of-rows read projection, ignoring row order but preserving multiplicity.
Original and fresh primary-key identities must be disjoint. Existing original
rows remain required; `preserve-original` is explicit. The data service itself
must be selected for the restart probe. Recovery and lock combinations are refused.
It selects a separate timing for the existing declaration, not concurrent old
ACK plus fresh work in one run.

Each POST has private fsynced intent/receipt and no retry. A confirmed4xx rejection
is scored as a broken fresh write; transport/5xx/receipt uncertainty is unscored.
An exact201 without backing rows or wrong inserted values is a scored content
failure. After direct backing rows pass, the controller requires exact app
readback, records its private digest-bound confirmation, regrades constraints,
restarts the selected database, and repeats app readback plus direct contents.
This catches read-only repairs and apparent success without persistent writes.
Public `fresh_work` retains counts/verdicts, not row values or paths. API history
reopens passed/failed/cancelled runs. Positive actual PG/HTTP/Python-LangGraph
source-repair tests and write-rejected/false201/wrong-row/lost-receipt/restart-loss
negatives pass locally with simulated Docker and scripted model choices.
This is synthetic CRUD proof, not multi-table transactions, checkout, payments,
replicas, exactly-once production delivery or general imported application proof.

Reference workflow distinctions inspected, not embedded:
https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/oracles/apps/gitea/application.py
https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/oracles/application_recovery.py

Fresh identity guard: immediately before the POST sequence the controller checks
original backing rows, selected volume/cluster and that every planned fresh
primary key is absent. A repair that precreates those keys cannot combine a
false201 with old rows to pass. The fixed read-only PG query binds composite keys
with typed values and rejects malformed evidence; SQLite uses its existing
independent absent-identity helper. This is a point-in-time check, not isolation
against a hostile application racing another writer.

## Old accepted work and fresh writes in one run

PG own-app graphs may declare both `data.acknowledged` (original/pre-fault,
after-fault or during-repair) and separate `data.fresh` with `timing: after-repair`,
`fixture`, `path` and `read_path`. This joins data continuity and resumed write
service in the same run, instead of choosing only one timing. The fresh fixture
is compiled against original plus originally acknowledged rows, so overlapping
primary keys are refused before execution. This first combined contract remains
PG-only, one declared table, preserve-original, no snapshot/lock combination,
and requires restart of the declared data service.

Original receipts remain immutable in `acknowledged-work.jsonl`; fresh transport
receipts go to `fresh-write-receipts.jsonl`, and read confirmation stays in
`fresh-work.jsonl`. Both explicit plans are retained in the private run contract.
`inspect-run` assesses each transport journal separately, never treats receipts
as independent backing verification and never resumes or retries an uncertain
write. Public results retain separate acknowledged_work and fresh_work verdicts.
Final app/direct/restart checks require originals, old accepted rows and new
rows together. Actual local PG/app/Python source repair and authenticated API
pass/fail/cancel/reopen checks cover this joined path. Lost old rows, rejected or
false fresh writes, lost fresh receipts/confirmation, and old or fresh rows lost
at restart fail. Docker/model choices remain simulated; this is bounded
synthetic continuity, not general transactions or replica durability.


## Contention with accepted and fresh work

The lock incident can now join that continuity contract. Original
`data.acknowledged` uses the default pre-fault timing only. All accepted rows are
independently checked before the lock, then belong to the full combined oracle
after release. Optional `data.fresh` creates new, disjoint identities after the
ordinary repair checks. Writes at `after-fault`, `during-repair` or standalone
`after-repair` in the original declaration remain refused for this incident.
There is no attempt to write through a deliberately exclusive table lock.

The fresh application read has one explicitly declared write table, selected
from its fixture, even when the backing fixture also declares other tables.
It requires every original, old accepted and fresh row in that table, with exact
typed values and multiplicity. The full independent backing oracle still checks
all declared tables, including the required unaffected table. It is not enough
to release a lock, serve cached rows, retain only old work, or silently lose
unrelated data. Restart and the lock's five samples spanning at least eight
seconds still apply. Separate receipt/confirmation/history contracts are
unchanged.

Actual local PostgreSQL/app/Python tests exercise pre-fault accepted rows,
confirmed blocking, scoped native release, fresh writes/readback and
restart/stability. Negatives include old/unrelated row loss, rejected or false
fresh writes, missing release/fresh evidence, restart row loss and no/wrong-target
repair. Authenticated API pass/fail/cancel/reopen retains the separate summaries
and private journals. Container/model choices remain simulated; this does not
add real Docker evidence, production workload durability or general lock repair.
