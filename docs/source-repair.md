# Explicit private source repair

This mode1 slice supports one explicitly built single-container owned app.
It is not automatic repository import, a hosted build service or a safe way to
execute untrusted Dockerfiles. Existing operator build/isolation prerequisites
remain. Graph/Compose source repair and source repair with a data adapter are
rejected. No dependency install, host shell, arbitrary build flags or Dockerfile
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
end-to-end proof. API model execution remains disabled.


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
