# Direct read-only seeded SQLite preservation

HTTP record checks remain useful but cannot prove backing storage stayed intact:
a service can return cached/correct-looking records while its database changed.
For an admitted declarative SQLite seed, the controller now separately verifies
the actual run-owned volume before fault injection and after repair, alongside
HTTP/data behavior and runtime topology checks. `data_verification` in the engine
result records verified/passed, checked-table count and expected fixture hash,
never raw rows or SQL output. No agent tool can invoke or write this oracle.

The fixed controller helper mounts only the admitted volume read-only, root
filesystem read-only, network none, capabilities dropped, no-new-privileges,
bounded CPU/memory/PIDs. Volume ownership labels are checked before the helper.
Only fixed code and strict declarative fixture data are supplied, no caller SQL
or scripts. It opens an existing non-symlink database in SQLite read-only mode,
sets query_only and uses one read transaction. It checks integrity, declared
column/type/primary-key schema and every seeded table's exact row multiset,
including duplicate/extra rows. Reads are bounded to expected rows plus one.
Missing table/schema mismatch is a verified failure; an inaccessible database,
SQLite exception, invalid reply or helper identity/removal failure is unscored,
not a guessed data-loss verdict. It never creates, resets or repairs the DB.

The helper remains for actual image-ID inspection and is explicitly removed.
Run teardown handles leftovers on failure. At baseline, any mismatch is an
invalid/unscored setup. At final grade, verified changed data blocks a pass even
if HTTP recovers; unreadable evidence remains unscored. Actor/root-cause
attribution is not inferred. The original HTTP checks still run independently.

The default exact-seed policy rejects new records in declared tables. It is suitable
for preserved fixtures, NOT a live transaction workload that intentionally adds
work. Extra undeclared tables are not examined. It is not an acknowledged-write
journal, cross-table business oracle, backup/replica verification, PostgreSQL or
MySQL adapter, or general database importer. Live WAL/journal modes may require
read-only shared-memory access the volume does not permit; those attempts fail
unscored rather than weaken the mount or retry writable. Host death, concurrent
writers and storage snapshots have their own limits; the result is the observed
read transaction, not proof of continuous durability. The helper runs as root
with dropped capabilities for existing root-owned fixture files; it is not a
hostile-build sandbox. Use approved/synthetic fixture data, not production
secrets, and preserve output/build-context isolation.

Owning SREGym Gitea database recovery oracle compares actual database members
and acknowledged records separately from app behavior. Korix implements this
narrower SQLite fixture-preservation boundary, not its replicas/archive/git/
acknowledged-journal mechanisms. Real local SQLite tests mutate/delete/append/
drop records and verify the oracle changes no bytes; controller tests show
healthy HTTP cannot mask data mismatch and unreadable storage is unscored.
Fake-Docker tests cover owned read-only selection and helper failures. New
real-Docker direct-oracle execution remains unverified here.


A separate `fault-preservation` lifecycle checkpoint now runs after the intended
symptom is confirmed and before agent handoff (or no-agent observation). A fault
that already changed preserved seed data or the selected runtime projection is
invalid/unscored, not a failed repair. Unavailable evidence is also unscored and
the agent is not started. The result stores `fault_data_verification` and
`fault_runtime_invariants` separately from final-grade evidence. Optional absent
oracles remain absent, never implicit checks. This is a stage boundary, not
continuous monitoring, and does not establish who caused a change. Final-grade
changes remain app failures without attribution to an actor. Local fake-backend
tests cover changed, unavailable and partial replies, skipped agent and cleanup;
new real-Docker execution of the extra checkpoint remains unverified.


## Opt-in preserved-original identity policy

An operator can set `app.data.seed.verification_policy: preserve-original`.
Omitting it keeps `exact`; unknown policies fail admission. Every declared table
must have one to four non-null INTEGER or TEXT primary-key columns and unambiguous
fixture identities. Schema/integrity checks stay required. The read-only oracle
looks up each original identity with parameterized SQL, at most two rows per
lookup, and requires exactly one row with every original value unchanged. Added
identities are permitted, not graded as correct or acknowledged business work.
No new-record count, payload, relation or duplicate-business-effect promise is
made. Empty original tables constrain only schema/integrity under this policy.

This follows the narrower part of upstream Gitea compare_records that permits
fresh identities while preserving originals. Its duplicate-issue/business,
acknowledged journal, git/archive and replica checks are NOT implemented here.
The policy is explicit because an application expecting exact records must not
silently accept additions. `data_verification.policy` records the selected
policy. Final evidence and pre-agent preservation share it; no agent tool can
change it. Seed readback itself remains exact before app startup.

Actual local SQLite tests confirm permitted additions, rejected changed/missing
originals/schema, strict default refusal and no oracle writes. The joined native
Python dependency lifecycle now also exercises an accepted additional record and
rejected missing original against actual temp SQLite while HTTP claims intact
records. Docker/provider decisions stay simulated. No new real-Docker or live
transaction/acknowledgement evidence is claimed.


## Composite identity tuples

Fixture columns marked primary_key form an ordered identity tuple (column order,
one to four columns). Composite tables use a table-level PRIMARY KEY and explicit
NOT NULL for each key column. The oracle compares actual PRAGMA key ordinals,
not merely whether each column is some key. preserve-original uses parameterized
AND-equality tuple lookups, bounded to two matching rows per original, and compares
the full original row. Same local id in two different tenants is valid; duplicate
whole tuples and NULL key parts are refused. Exact default continues to reject
added rows. Source guide: SREGym Gitea compare_records identifies issues by
(repo_id,index), distinct from globally identified users/repositories.

Actual local SQLite tests cover same id/different tenant, additions, changed
values, deletion and key movement, strict default, duplicate/null identities,
ordinal schema and unchanged DB bytes. The joined composite-scenario exercises
actual native-port API/SQLite/native-Python repair plus controller DB-process
restart/regrade. Its hidden functional checks include both tenants; direct data
verification independently catches changes. Docker/provider decisions remain
simulated. Optional TestLiveNativeCompositeIdentityCLI compiled, not executed.
This does not add foreign-key/business-duplicate checks, journal/acknowledged
transactions or a general SQL adapter. URI-escaped fixed readback paths avoid
special-character filesystem names becoming SQLite URI query parameters.
