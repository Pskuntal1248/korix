# Supported own-app onboarding (experimental)

`korix onboard --project DIR [--runtime-policy FILE] profile.yaml` compiles
explicit owned-app inputs, checks the controlled Compose subset and runs the
same effect-free admission as `admit` and `run`. No Docker/model calls, secret
reads, package installs or repository scripts occur. It never substitutes a
bundled fixture for an unsupported application.

The profile declares `apiVersion: korix/onboarding-v1alpha1` and `name`, then
exactly one input route: `compose`+`primary`, or `single`. Compose primary HTTP
port/readiness are taken from the declared service, not guessed from a manifest.
The single route declares exactly one image or project-relative Dockerfile build,
its explicit port and HTTP health path; optional writable paths retain the same
bounded temporary-filesystem semantics as the single runtime. No base image,
language, package-install command, start command or service port is invented. It also requires the existing
`agent` configuration, explicitly pinned `incident`, app-specific hidden
`checks`, at least one unrelated `preserve` check and phase `limits`. Optional
`config`, `data` (including explicit SQLite retained archive recovery) and `restart` use the existing shared contracts. Unknown fields,
aliases, multiple documents, unsupported Compose and missing/incompatible inputs
fail before execution. There is no default model, provider, key, price or spend
approval. Existing policies and tool/service/key grants remain required.

Default output is a small value-free readiness summary, not app checks, task,
records or configuration. `--scenario` emits the private admitted Scenario YAML
to stdout for the operator to save in a protected file and use with existing
`admit`/`run` commands. It does not write files or start a run. Generated YAML can
contain private authored data/checks/config; do not publish it or put credentials
in any profile. A successful result says runnable for this installed adapter,
not tested, compatible at baseline, or authorized to spend.

This removes manual assembly of internal scenario mode/app-port/fault wiring,
not the need for the owner to specify real business behavior and safe checks.
It is a bounded explicit configuration compiler, NOT automatic code-only import,
Kubernetes, general existing-Compose support, learned business correctness or a
completed mode1 product. Metadata discovery remains separate and runnable=false.

Tests use an independent temporary owned-app declaration (web/worker images and
owner-selected business/preservation checks), plus byte-identical round trips of
the existing JSON config/accepted-data/restart incident. CLI summary/private-YAML
and subsequent admission are tested without Docker or a provider. The joined JSON-incident actual-process native test now first invokes this CLI
compiler, parses its private scenario, then executes app writes, native repair,
independent verification and restart. Its container lifecycle/images/provider
remain simulated. This is still an explicit synthetic profile, not arbitrary
app onboarding or new actual Docker/model success.

Sources: the source-inspected SREGym Application metadata/deploy/workload split
is discussed in [reference map](core-reference-map.md). This implementation uses
Korix's [application runtime](application-runtime.md) and [admission](admission.md)
contracts rather than executing imported Compose or upstream deployment code.

## Single owned image or Dockerfile

This route uses the engine's existing single-container adapter. It does not
convert an arbitrary repo into a Dockerfile. Supply your own build declaration
or image, the installed container agent, pinned primary incident and real checks.
`primary` and `compose` must be absent. Graph-only config/data volumes and service
grants remain rejected. The graph `--runtime-policy` is rejected for this route,
not silently ignored. Existing single-runtime resource/isolation/build-trust
limits still apply; this compiler does not create a hosted hostile-build sandbox.

A profile's single-app block is one of:

```yaml
single:
  image: your-owned-image:version
  port: 8080
  health: {path: /ready}
```

```yaml
single:
  build: {context: web, dockerfile: Dockerfile, port: 8080}
  health: {path: /ready}
```

These fragments are not complete profiles. Both still need explicit incident,
agent, business checks, unrelated preservation checks and phase limits. A
successful compile only says structurally runnable by this adapter. Baseline,
confirmed fault, intended operation failure, preservation, agent action and final
hidden checks are still required. Do not use a primary process-crash incident if
all preserved checks depend on that same stopped process: the runner must reject
that invalid preservation setup before handing it to an agent.

Independent temporary image/build profile tests prove parsing, exact checks,
path/grant validation, no generated provider/model and private summary boundaries.
The two actual native Python CLI tests now use the public compiler's generated
single-app Scenario before config/crash injection, scoped repair, independent
functional/preservation checks and durable history reopen. Their local HTTP
server supplies a deliberately unaffected path for preservation; this is not a
real container process-crash survival claim. Docker/backend and provider decisions
remain simulated. Real-Docker validation and general code-first import are open.


The same compiler is now available through an authenticated owner-local
[discovery/register/start/history API workflow](own-app-api.md). It still needs
explicit app-specific choices; it does not infer business correctness or turn
arbitrary source into a runnable app. The CLI compiler remains effect-free.

## Independent authored diagnosis through onboarding

Graph profiles can now include `diagnosis: {component: db, cause:
json-config-value-invalid}` and explicitly grant `submit_diagnosis` alongside
repair tools. YAML and structured JSON preserve these controller-only labels
through the same admission and scenario execution. The field is not copied into
the agent task; authors must still avoid revealing answers in their own task.
The exact cause vocabulary must be provided separately if an experiment needs
it. Missing/wrong diagnosis fails combined scoring even when repair passes;
correct diagnosis cannot excuse failed repair. Safe history/export includes only
verified/submitted/passed/reason, not expected labels or raw diagnosis content.

This is exact authored-label evaluation, not semantic diagnosis reasoning or
an LLM judge. It requires the graph backend; single-container onboarding rejects
it rather than accepting an unavailable submission adapter. The native Python
HTTP/TCP/SQLite diagnosis suite now begins at the public onboarding CLI and
covers wrong/missing diagnosis and correct-diagnosis/bad-repair outcomes. Docker
and model responses remain simulated/scripted, with no new runtime/model proof.

## Private source candidates

Explicit single-container build profiles can opt into [bounded private source
repair](source-repair.md). This keeps registration/original inputs unchanged,
adds scoped native read/edit/rebuild tools and independently confirms image and
selected runtime preservation. It is not general repository import or actual
Docker/model validation.

For a controlled graph, authored source-behavior-regression version2 permits one fixed allowed build service selected by top-level `source.service`. It uses the same private candidate tools with graph data/runtime/restart checks. See [source repair](source-repair.md). General graph source generation is not supported.

Optional top-level `stability: {samples: 3, interval: 1s}` requires a passing
repair/restart to hold across bounded independent service/data/runtime/business
samples. Its failure is separate from restart failure. See [repair stability](repair-stability.md).
