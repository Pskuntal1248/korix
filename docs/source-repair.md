# Explicit private source repair

This mode1 slice supports one explicitly built single-container owned app.
It is not automatic repository import, a hosted build service or a safe way to
execute untrusted Dockerfiles. Existing operator build/isolation prerequisites
remain. Version1 remains single-app without a data adapter. The separately declared
version2 graph route below permits one fixed source target with the existing
graph data/runtime oracles. No dependency install, host shell, arbitrary build flags or Dockerfile
editing is added.

Declare `single.source: {inputs: [Dockerfile, app.py], editable: [app.py]}` in
an onboarding profile. Inputs are relative to the declared build context,
explicit regular nonsymlink files, at most64 files and1MiB total, each at
most64KiB. Editable files are selected Python/JS/TS/Go source, at most8. Dockerfile
must be included and cannot be editable. Only these selected inputs are copied
to a new private per-run candidate. A Dockerfile needing omitted files fails;
there is no fallback to the original repository. Selected input digests are
checked before materialization. Replacement-fixture bytes are pinned separately
in admission and checked again immediately before injection. Registration reload
and run start reject changed selected inputs or replacement bytes. Original source and registration are not edited.
This is an explicit trusted-input list, not a credential scanner.

Use authored incident `source-behavior-regression` version1, target `app`, key
naming the editable source path, value naming a project-relative replacement
fixture, expectedCheck naming an app-specific business operation. Preserve an
unrelated operation. Baseline must pass; injection builds/deploys the replacement
and the declared symptom must fail before repair. Replacement content is not
shown as hidden grading truth. The recipe is inspired by source replacement,
not an implementation of SREGym's Kubernetes ConfigMap/subPath overlay.

Opt into `read_source`, `write_source`, `rebuild_app` tools alongside HTTP
observations, `llm` and `submit`. Reads/edits are confined to editable candidate
files. Editing does not change the running app until rebuild. Rebuilds use fixed
candidate context/default Dockerfile, with a four-candidate budget including
injection. Each candidate image ID is read independently and actual deployed
image ID must match. Original selected resource/isolation/network/mount runtime
projection must remain unchanged, except for that confirmed image transition.
An observed deployment/evidence failure prevents later tool-error suppression
from yielding a verified invariant result. App-specific checks, fault
compatibility and preservation decide repair success, not tool return text.

`source-repair.jsonl` persists value-free snapshot/edit/build/deploy stages,
source digests and candidate image IDs. `inspect-run --out DIR` reopens it,
including incomplete failed attempts without inventing a result. Candidate files
and raw source/tool content remain private local artifacts. Safe API export does
not export candidate files or raw source; safe result/export includes bounded source snapshot/build/deployment counts
and last-deployment/evidence-failure flags, including failed/cancelled attempts.
These are process evidence, not a source-repair correctness verdict. Digests,
image IDs, source names and contents stay private. Full raw source history and
crash/restart candidate recovery remain future work.

Validation includes input drift/symlink/build-metadata refusal, immutable-input
change, failed build, wrong deployed image, runtime drift and evidence-sink
failure. The joined native integration starts at public onboarding, runs an
actual Python HTTP app and the actual Python/LangGraph agent through native tool
calls, manifests a business regression and repairs it. Wrong repair and edit
without rebuild fail independently. Docker/image replies and provider decisions
are simulated. No actual Docker build/deployment, external model competence,
paid call or production hostile-build isolation is proven.

The authenticated own-app API registration/start/result/export/reopen test covers
passed, failed and cancelled attempts through the shared runner, including
independent HTTP business/unrelated checks, original source preservation and
reopened source summary. The agent peer is an actual scripted Python process
when native tests are enabled, not an external model. Source backend/build
operations in this API plumbing test are simulated; the separate actual
Python/LangGraph production-backend source test owns candidate/image semantics
with simulated Docker replies. These evidence layers are not a real Docker API
end-to-end proof. Browser-selected API model execution remains disabled. An opt-in operator-owned single-profile allowance is described in [Flaskr model API gate](flaskr-real-model-api.md); its actual Docker/paid-model join remains unverified.


## Restart and traffic validation

The production-backend native source test now enables the existing admitted
`restart: [app]` probe. Repaired source must still satisfy business/unrelated
checks and selected runtime constraints after its process restarts. A synthetic
candidate that serves correctly once but changes on second boot fails independent
restart grading, rather than passing on its first healthy response. The positive
case also records bounded read-only business traffic during the fault/repair
interval and verifies its stopped/verified summary. Expected failure samples are
observations, not failures of final repair. This does not guarantee continuous
availability during rebuild or implement a Kubernetes rolling rollout. These
remain actual local Python process/native-tool tests with simulated Docker and
scripted provider decisions, not real deployment or model-quality evidence.

The confirmed [source preparation route](source-preparation.md#source-repair-from-the-confirmed-snapshot) can now supply a generated Dockerfile plus separately pinned private fixture inputs to this same repair contract. Fixtures are not app COPY inputs or agent-editable source. This does not infer setup or relax build trust.


## One declared source target inside a controlled graph

Authored incident `source-behavior-regression` version2 supports a policy-admitted
Compose graph with one explicitly built source target, including a nonprimary
service. Declare top-level onboarding `source: {service: db, inputs:
[Dockerfile, app.py], editable: [app.py]}`. Incident target must be that same
service; `agent.allowedServices` must include it. The target needs a local build
using default Dockerfile, existing trusted-local-build policy and the same
small selected-file limits. This is not arbitrary Compose execution or general
multi-service source import. Single-app profiles still use `single.source`.

The same three source tools address only that fixed source service. They take
no caller service/container/build context. Read/write source does not reach
other graph services or hidden fixture files. Rebuild retains that service's
current admitted environment/command/resources/volumes/network and authorizes
only its confirmed new image. Other services retain original image/runtime
constraints. The graph mutation-boundary oracle still checks nonwritable env,
config and all-service runtime, latching violations across later submit.
The existing direct SQLite/preservation/readiness/liveness and restart oracles
are independent of source tool success. No general PostgreSQL/MySQL is added.

Joined native validation starts at public own-app onboarding and runs actual
Python API/TCP dependency/SQLite/native-agent processes with source regression,
repair, data preservation and dependency restart/regrade. Wrong source,
no-rebuild, backing-data corruption and unrelated-service runtime drift cannot
pass. Source read/edit/rebuild/image operations use the production backends
with simulated Docker replies and scripted provider decisions. No real Docker
or model-quality proof, general graph source preparation, source crash recovery
or new model-callable tool is claimed.


### Graph API lifecycle evidence

The fixed-service graph route now also has a joined authenticated API test:
production project registration/admission, start/shared CLI runner, source fault
and private rebuild through the production graph/backend, independent operation,
direct SQLite data/runtime constraints, dependency restart, result/export and
history/registration reopen. Passed, wrong-repair failed and agent-stage cancelled
runs preserve separate terminal outcomes, confirmed source deployment summaries
and cleanup. `inspect-run` reopens their actual private source stage journal.
Changed replacement fixtures or selected source inputs disable restored binding
and reject a stale start before effects. Safe result/export excludes private
source paths/content/digests. The test runs actual trusted Python app/TCP/SQLite
and scripted Python tool protocol processes; Docker replies and repair choices
are simulated. The existing API still rejects model execution, and this adds
no real Docker, native-model intelligence or general application support.

Optional [repair stability](repair-stability.md) extends the joined fixed-source
graph flow beyond one passing restart. Native actual-process tests catch late
SQLite corruption, other-service runtime drift and dependency readiness loss;
production API/history retains stable/regressed/cancelled stability evidence.

Source snapshot publication is now staged/fsynced/verified before atomic rename.
`inspect-run` separately classifies retained source/journal state after an
interruption; pending deployment never becomes success. No automatic resume or
source overwrite. See [source crash recovery](source-crash-recovery.md).


## Exact per-run candidate closure

Per-run source candidates now reject every unselected file and symlink, including
nested inputs. Selected editable files can change; immutable Dockerfile/modules
must match the original admitted bytes. Read/write source checks the candidate,
and rebuild checks before Docker build and again after build before any deploy.
The independent runtime oracle also rechecks candidate closure after agent work,
restart and stability. Observed candidate failure latches as unscored evidence
loss even if the extra file is removed or the agent submits healthy HTTP output.
Retained candidate inspection refuses unexpected input rather than reporting it
as verified source. Original whole-project selection may contain more reviewed
files; the smaller per-run candidate still contains only its source allowlist.

Unit negatives add input before/during/after build, reject nested/symlink/missing
inputs and check latched failure after removal. The actual Python/Node graph
source path also adds an unexpected candidate file after the agent, then requires
unscored independent evidence failure. Docker remains simulated. These checks
observe filesystem state at boundaries, not continuous monitoring or hostile
host/build isolation; races between inspection and external mutation remain.
