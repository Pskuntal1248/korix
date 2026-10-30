# One effect-free admission contract

Roots first: syntax validation, runnable admission, deployment and successful
verification are different states. `korix validate` checks schema and selected
paths. `korix prepare` discovers metadata, not a runnable app. `korix admit`
compiles an explicitly authored own-app scenario for this installed runtime.
None builds images, reads model keys, starts containers or proves a real run.

```
korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/scenario.yaml
```

A successful admission says runnable=true for the supported runtime contract,
not successful=true. Run/compare/operator-server setup now all use the SAME
admission package, avoiding separate lists that drift on support. Runtime
backends retain their own checks as defense in depth. Existing CLI run policy,
private-output isolation, graph input-digest recheck, phase limits and cleanup
remain in place. Relative and absolute project roots compile consistently.

Before effects, admission checks schema, incident resolution, contained paths,
agent container/tool support, selected runtime, resource/build-trust policy,
whole graph topology/readiness/ports, primary/check/fault targets and available
injection types. Explicit graph SQLite seed admission is described in [data/reset](data-reset.md).
Unsupported generic migrations/fixtures, file faults, generic network/
memory/storage/source faults and unavailable tools fail explicitly. Single-container
process kill and config-env are supported; graph also supports explicitly declared SQLite selected-table loss with retained verified run archive, config-env, process-kill and explicit nonprimary network_isolation (no params) and bounded dependency cpu_quota reduction.

This closes a previous gap where a schema-valid but unsupported single-runtime
fault or app.data could reach setup before rejection. It does not add those
capabilities by calling them supported. API model-enabled experiments and
comparison model runs retain separate hard gates. Admission is not approval to
spend, disclose app data, trust arbitrary imported builds or run hostile code.

A runnable own-app path still needs an operator-authored Docker/Compose subset,
readiness, fault/symptom and hidden preservation/grade checks. Automatic general
project import, broader data adapters, real-Docker reset proofs, source/image/data identities and
broader runtime capabilities remain work. No silent prepared fixture fallback.

Automated tests cover single/graph admission with no Docker, shared admit/run
unsupported-fault rejection before output creation, missing service targets,
unknown policies, generic-data refusal and relative-path regression. Existing
shared-runner lifecycle/native-agent/6fresh-comparison tests run after refactor.
These are automated proofs of contracts, not additional real Docker runs.

The [onboarding compiler](own-app-onboarding.md) generates this same Scenario
from explicit owned-app inputs and calls this admission, with no separate runtime
support list or fixture fallback. It adds no execution or spending authority.

Unsupported fault compositions now fail before project/policy reads or effects:
network isolation or CPU reduction needs its own target, not another fault on
the same service; multiple missing/value-changing JSON faults cannot select the
same service/key. Independent service targets and distinct JSON keys remain
valid compositions subject to all other checks. Config plus process faults on
the same service remain accepted when otherwise compatible; only ambiguous or
unsupported target/key combinations are refused. Direct graph setup repeats the
pure composition gate before runtime calls. This does not add new fault engines
or prove composed real-Docker behavior.
