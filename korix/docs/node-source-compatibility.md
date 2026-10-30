# Explicit Node.js source compatibility

The same own-app compiler, confirmed source preparation, Go runtime and Python
native-tool agent can repair an explicitly selected Node.js HTTP app. The joined
compatibility fixture has no framework or npm dependencies: `server.js` imports
Node's HTTP module and a selected immutable `records.json` module. It is a bounded
example, not automatic detection or support for arbitrary Node repositories.

A source-plan request explicitly selects `base_image: node:22-alpine`,
`files: [server.js, records.json]`, `command: [node, server.js]`, port8080 and the
existing separately selected Python agent context/files. No install argv is
needed. Preparation executes none of these files. Confirm its exact digest to
register the prepared snapshot. The owner still supplies readiness, business
checks, preservation, a pinned incident and the agent grants.

The single source repair contract selects `inputs: [Dockerfile, server.js,
records.json]` and `editable: [server.js]`. All generated COPY inputs must be
present in the candidate; omission is not repaired by copying the original
repository. Incident replacement is separately selected through fixture_files,
never part of the app context. Only server.js can be read/edited with source
tools. records.json and the generated Dockerfile remain immutable.

The native test starts from public own-app onboarding and the confirmed-source
variant uses the generated Dockerfile/snapshot. It executes actual Node22 source
with current candidate modules and an actual Python/LangGraph native agent. The
fixture's business route fails after confirmed source replacement, is repaired
only after rebuild, and must retain unrelated exact JSON records through restart.
Wrong repair, no rebuild and a first-boot-only repair fail. Scoped writes to the
immutable module and reads of hidden replacement are refused.

The production authenticated API test joins source-plan/digest confirmation,
registration, start/shared runner, actual Node app, Python scripted gateway peer,
private source repair, independent business/JSON preservation, restart, terminal
result/export, history/registration reopen and retained candidate assessment.
Passed, failed, cancelled and restart-regressed outcomes remain distinct. Source
and module files stay unchanged in the registered snapshot and original project.

Docker build/image/lifecycle replies and agent choices are simulated in these
tests. Native LangGraph/provider simulation and scripted API peer are distinct
evidence. No generated Node image has been built on real Docker here, no live
model competence is established, and in-memory JSON projection is not a direct
database or transaction durability oracle. The explicit JSON module is immutable
input, not a writable application database. General npm installs, Express/Next.js,
bundling, TypeScript compilation, websockets and distributed Node apps require
separate explicit setup and validation. API model execution remains disabled.

`test/node-source/server.js` and `records.json` are trusted synthetic fixtures.
The local check entry point now requires an installed Node runtime as well as
the selected Python environment; it never installs either. Missing Node fails
explicitly instead of silently dropping this compatibility test.

## Node SQLite dependency behind a separate Python API

A second explicit compatibility path replaces the TCP dependency, not the primary
HTTP app, with `test/multiservice/node-sqlite/server.js`. The actual Node process
opens the retained SQLite file read-only with built-in `node:sqlite`. The Python
API reaches it over real line-JSON TCP. The same source binding selects service
`db` and `server.js`; the agent stays Python/LangGraph. The Node dependency is
replaced, diagnosed, edited and rebuilt while the Python API stays separate.

The Go-owned seed and direct SQLite oracle are not rewritten for Node. The oracle
opens the backing file independently, compares exact records, and checks named
volume identity through the existing runtime contract. This goes beyond the
immutable JSON module example above. The source fixture implements a bounded read plus explicitly enabled synthetic
create operation, not arbitrary SQL or migrations.

The joined native test executes real Python HTTP, Node TCP/SQLite and Python
LangGraph processes through the production graph/source engine. It covers repair,
wrong repair, no rebuild, direct backing-record corruption, unrelated runtime
drift, evidence failure and late data/readiness/runtime regression. Successful
repair must survive dependency restart and bounded stability samples. Independent
record corruption must fail even after the behavioral fix is accepted.

The authenticated production API test joins explicit project/profile onboarding,
registration, shared start/runner, actual mixed-language services, scripted Python
gateway peer, result/export/history and reopen. Passed, failed, cancelled, late
instability and cancellation during stability stay distinct. This graph path
uses explicit existing project files, not a generated source-plan snapshot.

This requires Node with built-in `node:sqlite` (locally exercised on v22.23.4,
where it is experimental). The local gate probes the module and fails explicitly
when absent; no packages are installed. The fixture Dockerfile declares
`node:22-alpine` but that image has not been built or executed here. Docker
lifecycle/image/volume answers and provider choices remain simulated, so these
checks do not prove real container isolation or mount persistence. SQLite
record/accepted-write preservation is not PostgreSQL, general DB/framework support,
transaction durability, replica membership, concurrent workload or live model
repair competence. API model execution remains disabled.

### Accepted records across source repair

With explicit `data.acknowledged` and `preserve-original`, the trusted synthetic
Node dependency accepts a two-column create through the Python API. SQLite's
INSERT completes before ACK. A duplicate primary key is refused, not overwritten.
The request exposes no SQL and is available only with `ACK_WRITES=enabled`.

The joined native source-repair test now creates accepted records after the fault,
then edits/rebuilds/restarts the JS dependency and independently reconciles the
backing rows. Another mode spaces writes across the actual Python agent's source
repair steps, waits for receipt evidence on both sides of rebuild, and reconciles
them through the shared during-repair write path. Receipts are synced to private
evidence. A synthetic false-ACK service fails before agent execution, unscored;
a real accepted row deleted after the repair fails direct data verification,
scored. Repair does not erase accepted data obligations.

The production authenticated API graph test also creates accepted records after
the source fault, requires direct backing reconciliation and successful restart
where applicable, and reopens private synced receipt history. Public result/export
keeps counts and booleans, not record contents, request digests or receipt events.
This uses the existing shared receipts/oracle path, not a Node-specific grader.

These are bounded two-record synthetic writes, not retry-safe distributed
transactions, crash/power-loss recovery, load capacity or concurrent-writer
correctness. The source regression breaks reads while leaving the declared write
route available; availability during arbitrary source faults is not promised.
