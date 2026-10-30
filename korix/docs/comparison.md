# Fresh-run comparison coordinator (experimental)

`korix compare` expands a bounded comparison into independent calls to the SAME
single-run engine. It does not simulate agent scores, skip environment setup,
or use a special scoring shortcut. Variants reference ordinary runnable
custom_fault/incident_library scenario files. Their app, fault/incident, hidden
checks, preservation, workload and time limits must match exactly; only agent
and metadata may differ. Paths in comparison JSON resolve relative to its file;
paths INSIDE scenarios still resolve relative to --project.

```
korix compare --plan --project test/agent-e2e examples/comparison.json
korix compare --project test/agent-e2e --out /private/new-comparison examples/comparison.json
```

The example deliberately runs the SAME scripted agent twice. It is a wiring
example, not a meaningful comparison of intelligence. The output path's parent
must exist; the output directory must not exist and must be outside the project.
Run from the repository root. No automatic rerun/resume or deletion is done.

2..5 variants,1..5 repeats, maximum20 total deployments including controls.
Repeats are interleaved a,b,control,a,b,control rather than grouped by variant.
Every case gets a fresh engine run ID, app/agent deployment and run-owned state;
confirmed teardown is required BEFORE another starts. Unknown or failed cleanup
stops the entire comparison. Cancellation stops future cases after teardown.
Existing checkpoints are never overwritten by a new CLI invocation. A crashed
comparison remains running/incomplete on disk, not automatically complete.

Optional controls run the same resolved fault with no agent, separating
observed autonomous recovery from an agent repair. Every case records its own
baseline, injection, manifestation, preservation, grade and teardown evidence.
The private comparison.json checkpoint is fsynced/atomically replaced before
and after each run. Per-case engine evidence lives in case-id/evidence.

Aggregates show attempted/scored/passed/unscored counts and mean score over
scored verdicts only. Unscored/missing results are NEVER zero scores, and no
score means no mean. Scores describe the configured checks, not overall app
quality. CLI returns3 for unscored/cancelled/blocked outcomes, not successful
completion by omission. A scored failing control is a finding, not an engine
error. There is no statistical ranking, confidence interval or GUI/API route yet.

Model-enabled EXECUTION remains disabled here pending an explicit whole-
comparison cost/privacy approval contract and independent spending protection.
--plan can inspect model-enabled declarations without reading keys or calling
providers. This is not authorization to run paid variants via another route.

The shared Compose subset/resource policy/readiness preflight applies with
--runtime-policy. It does not enable arbitrary imported Compose execution.
Generic data schemas/fixtures and unsupported faults/tools fail before runs.
Only config-env faults are currently supported for graph comparisons; the
single-container runtime also supports process kill. The supported tools remain
the ordinary gateway allowlist, not unrestricted shell or filesystem access.

The common SHA256 is a DECLARATION fingerprint, not actual source/image/data
identity. comparable=false is deliberate until full source/image/dataset pinning
and reset proof exist. Mutable builds/tags, vendor state and environment drift
can still confound runs. Do not call this a reproducible model benchmark yet.

Automated coordinator tests cover bounded expansion, matching conditions,
control compilation/interleaving, blocked cleanup, model gate, durable reopen,
unknown scores and evidence sink failures. CLI tests run6fresh fake-backend
app deployments with real hidden HTTP checks and gateway actions, checking4
repairs+2no-agent failures, unique run IDs and cleanup before completion. These
are not6real Docker runs. Existing real Docker evidence is separate.
