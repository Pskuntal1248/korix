# One combined real run (prepared, not approved, not executed)

This document consolidates the remaining runtime gates into one owner-run
sequence on one Docker machine. No owner approval for this run exists, and
no grant, key read, spend, push or schema disclosure is authorized by this
document. Nothing here has executed against a real Docker daemon or a real
model. Simulated checks passed in tests; every runtime claim below is
pending. Each stage says what it proves and what it does not. Stop at the
first failure and report the durable run ID/output; do not retry paid or
mutating steps automatically.

## Prerequisites that stay owner decisions

1. **Candidate delivery.** This batch (repo-inference, schema discovery,
   capacity preflight, `korix assess`/`korix bootstrap`, `korix data-plan`,
   model-approval grant flow, flaskr fixture, live gates) is unpushed.
   It runs from a pushed commit the owner approves or from the preserved
   candidate archive.
2. **Machine.** A machine with a working Docker daemon. Native Windows
   still needs the published-main validation from the earlier prompt and a
   Docker Desktop install; it is not assumed.
3. **Grant, model, key, spend.** The model-approval contract is
   single-use, profile-digest-pinned, expiring within 24 hours, capped at
   1..10 calls, 1..4096 tokens per call, and at most $0.05 per run. The
   model, provider, current prices, a dedicated lifetime-capped key, and
   the one paid attempt each need explicit owner approval before any grant
   is written. Prices must be re-verified against the provider at proposal
   time; none is quoted here. Keep keys out of chat, source and
   screenshots.

Synthetic data generation (Mockaroo) is NOT part of this run: generation
would need its own approval naming the exact inline payload. A loader now
exists at compile/contract level only: `korix data-load --plan P --rows R
--db DB --confirm-surrogate-keys` validates a reviewed plan against its
generated rows fail-closed (blockers, unknown preconditions, unconfirmed
surrogate keys, row counts, PK range 1..N, FK membership in the parent's
generated key set, null/missing values) and applies inside one sqlite
transaction after a per-table COUNT(*)==0 re-check (test: real temp db,
FK-integrity query, double-load refusal). It is NOT runtime-verified
against a containerized app and nothing has been generated or uploaded:
`korix data-plan` output is still a plan only, and no Mockaroo call, key
read, or schema disclosure has happened.

## Stage 0: candidate sanity on the run machine (unpaid)

```
go build ./... && go vet ./... && go test ./... -count=1
```

Proves: the candidate compiles, vets and passes its simulated suite on
that machine. Does not prove: Docker, network, or model behavior.

## Stage 1: repo-first baseline with real measurement (unpaid, real Docker)

```
korix assess test/flaskr-model/app
```

Review the printed proposal and its `proposal_digest`. Resolve any blocking
questions it reports. Then, confirming that digest and declaring a
provisional resource envelope for this measurement-only run:

```
korix bootstrap --project test/flaskr-model --proposal-dir test/flaskr-model/app \
  --context app --name flaskr-baseline \
  --confirmed-digest <digest printed above> \
  --port 8080 --readiness-path / \
  --business-path / --business-status 200 \
  --envelope-memory-mib <value> --envelope-disk-mib <value>
```

The business path is `/` (the blog index), which exercises the app's real
stack through SQLite reads. `/hello` is liveness only and is not a
business check. If `assess` reports the Dockerfile's port/readiness as
resolved, the matching flags must agree with it; operator confirmation,
not inference, binds the run.

Proves: the generated/confirmed setup builds on real Docker, reaches
readiness, serves the exercised business route under bounded spanning
traffic, and yields the first measured profile candidate: per-service
idle/load/peak docker stats working set (never RSS), CPU p95, build peak
and image size, with unknowns recorded as -1. Does not prove: persistence
(SQLite is reseeded per rebuild), other routes, or any fault handling.
The measured profile candidate gates scored runs only after promotion
(below) and an operator scored-admission policy declaration.

## Stage 2: real-model fault-repair through the local API (one paid attempt)

The flaskr app setup is derived from the repository through inference, not
hand-authored: `korix infer --emit-profile` on `test/flaskr-model/app`
produces the application-facing profile, and
`TestFlaskrOnboardingJoinsThroughInference`/`TestInferEmitProfileCLI`
prove it equals the reviewed fixture on every application-facing field.
The experiment sections (incident binding, agent, checks, preservation)
stay operator-authored from the reviewed fixture profile; the grant binds
the canonical digest of the complete combined profile via
`korix onboard --project test/flaskr-model --profile-digest test/flaskr-model/profile.yaml`
(static admission only; reads no key, calls no provider).

After owner approval of model, provider, prices, dedicated capped key and
the single attempt, write a private server config outside every project
tree:

```json
{
  "projects": [{
    "id": "flaskr",
    "name": "flaskr-controlled-ordering-repair",
    "project": "<absolute path to test/flaskr-model>",
    "model_approval": {
      "id": "<unique lowercase id, never reused>",
      "project_id": "flaskr",
      "profile_sha256": "<digest from onboard --profile-digest>",
      "expires_at": "<RFC3339 UTC, within 24 hours>",
      "env_file": "<absolute path to the key file, outside every project>",
      "model": "<reviewed OpenRouter model id>",
      "provider": "<single provider slug>",
      "max_calls": 10, "max_tokens": 4096,
      "input_usd_per_million": <current price>,
      "output_usd_per_million": <current price>,
      "max_run_usd": 0.05
    }
  }]
}
```

Remove any stale exported `OPENROUTER_API_KEY` (an exported key takes
precedence over the file). Then one attempt:

```
KORIX_REAL_MODEL_APPROVED=yes \
KORIX_REAL_MODEL_CONFIG=<absolute config path> \
KORIX_REAL_MODEL_HISTORY=<fresh empty absolute history dir> \
go test -tags realmodel -count=1 -v -run TestLiveFlaskrRealModelAPI ./cmd/korix
```

The test drives the product's local API (list projects/discovery, onboard,
start, wait, reopen history, export) against real Docker with the injected
ORDER BY regression, records provider-reported calls and cost, checks
runtime invariants and source-repair evidence, independently re-checks that
no run-labeled containers/networks/volumes remain, and verifies the original
project source is unmutated.

Proves: one real model call chain repaired the injected fault under the
approved caps, with durable history and verified cleanup. Does not prove:
general repair ability, other models/providers, billing guarantees
(provider enforcement is a documented dependency), or data durability.
Whatever the outcome, the attempt is consumed; a retry is a new approval.

## Scored admission chain (implemented; graph runs only so far)

`korix bootstrap` records `app_sha256`, `workload_sha256` and `measured_at`
and persists the candidate as `<out>/bootstrap.json`.
`korix profile-promote` turns a passed measurement candidate into a
`capacity.Profile`: it refuses failed/incomplete/unknown (-1) candidates,
requires verified exercised business traffic with zero failed requests and
real samples (simulated or traffic-less candidates are not evidence), binds
the content digest of the declared source/build inputs, probes the host
fingerprint live (OS, arch, RAM, Docker server version/type/data root, VM
flag), requires explicit operator-declared agent and image bounds (recorded
as declared, not measured), and never overwrites an existing profile. The operator runtime-policy file gains
`scored_admission` {measured_profile, headroom, exclusive_experiment,
max_profile_age_hours}; `admission.Compile` then refuses any run whose
scenario app setup, workload or source-input content digest mismatches the
profile, whose measurement is stale, whose host fingerprint differs (a
different daemon/VM/runtime config is a different host), or whose preflight
is short/inconclusive. A policy file without `scored_admission` changes
nothing for single-app runs, so the block never silently means resource
admission on an unguarded path. Bootstrap measurement never requires an
already-promoted profile (no circularity). Tested at compile level only; no
scored run has executed under it. Under an exclusive-experiment declaration
the gate attaches per-container hard caps (app at summed measured peaks,
agent at its declared bound, each times headroom); the run path refuses to
start a container it cannot cap, so the declaration is never claimed
without enforcement.

## Remaining gaps this run does not close

- **Experiment derivation.** The repo-first goal is to derive incident /
  fault candidates, agent defaults and check candidates from the
  repository; that is NOT implemented. Today those sections are
  operator-authored, which does not meet the goal.
- **Synthetic data.** Loader exists at compile/contract level
  (`korix data-load`: SQLite-only, existing empty local file,
  foreign_keys ON, full rollback; tested against real temp sqlite only).
  Mockaroo generation itself still needs explicit approval naming the
  exact inline payload, and containerized-app load execution is
  unverified.
- **Experiment derivation.** `korix infer --emit-candidates` now derives
  route/check/workload/fault/agent candidates from repository evidence
  (compile level). Candidates are unverified, not wired into admission,
  and operator-authored experiment sections remain the active setup
  until a confirmed candidate path is built.
- **Windows-native execution of published main** (separate earlier prompt).
- Any push, account change, or spend beyond one explicitly approved
  attempt.
