# Owner-local execution API (experimental)

Backend first. This server is a real interface to the same CLI runner, not a
frontend mock. It does not implement the full Korix product. Generate the exact
versioned route/JSON-schema/example contract with `korix api-contract`.

## Operator setup

`korix serve --config /private/experiments.json --history /private/history
--token-file /private/local-api-token --listen 127.0.0.1:8080`

Those flags must be on one command line. The operator JSON is an allowlist:

```json
{"experiments":[{"id":"owned-app-resilience","project":"/path/to/project",
"scenario":"/path/to/resilience.yaml","runtime_policy":"/private/policy.json"}]}
```

Paths are operator configuration, not browser input. Policy is required only for
the graph runtime. Current API refuses model-enabled experiments and benchmark
execution. CLI model support remains separate; no new paid execution is approved
by launching a server. A later provider-approval contract must explicitly cover
privacy, model/provider routing, limits and external key cap before API enables
those runs. No browser key entry/store or provider setting mutation is included.

History/token must be OUTSIDE every configured project and build context. A new
random256-bit bearer token is written to an exclusive0600 file, not stdout/URLs.
Existing token path is never overwritten. On restart choose a new token file or
remove the old token deliberately after all clients disconnect. Never commit it.
History has an exclusive process lock; two services cannot own the same store.

Listener requires explicit loopback IP. Requests require the exact listener
Host and `Authorization: Bearer <token>`. Optional `--origin` allows exactly one
frontend Origin with narrowly scoped preflight/CORS; otherwise browser requests
with an Origin are refused. There are no cookies or credentialed wildcard CORS.
Same-origin hosting is not supplied. This is not production/multi-user auth or
public uploaded-code build hosting. Tokens stay in the authorized local client
memory, never localStorage, logs, URL query parameters or project uploads.

## Implemented operations

- GET `/v1/capabilities`: actual routes and missing capabilities.
- GET `/v1/experiments`: operator-allowlisted experiment summaries.
- POST `/v1/runs`: `{"experiment_id":"owned-app-resilience"}` and bounded
  `Idempotency-Key` header. Returns202 with durable run record. No arbitrary
  shell command, host path, key or YAML allowed in this request.
- GET `/v1/runs`: durable summary history, latest first.
- GET `/v1/runs/{id}`: reopen run status, browser-safe result and explicit gaps.
- POST `/v1/runs/{id}/cancel`:202 requested, not cleanup-completed.
- GET `/v1/runs/{id}/result`: browser-safe result;409 when missing/not ready.
- GET `/v1/runs/{id}/events?after_seq=N`: SSE with ordered durable seq. Also
  accepts Last-Event-ID. Use fetch streaming to supply Authorization, not URL
  tokens or unauthenticated native EventSource. Invalid/ahead cursor fails.

Unknown fields/trailing JSON in requests fail. Backend admits ONE active run per
service, not a fictitious parallel scheduler. Repeat idempotency keys return the
same durable run even after restart. Change the key for a deliberately new run.
Run is not marked pass without a real result AND persisted teardown confirmation.
Cancel remains pending through bounded engine teardown. API disconnect does NOT
cancel a run. Graceful process shutdown requests cancel and waits for teardown.

## Durable evidence and restart

Private run directory contains run.json, events.jsonl and existing engine
result/phase/incident/plan/audit artifacts when produced. Writes use fsync and
atomic record replacement. Phase events are emitted only after ledger writes,
and event persistence errors fail the runner closed. Torn/corrupt event history
is an error, never silently returned as complete. On restart active attempts
become interrupted with cleanup UNKNOWN, not resumed/passed or silently deleted.
The local service blocks new runs if interrupted work needs operator review; no
automatic host cleanup or retry is implied. Manual inspection/scoped cleanup
workflow remains to implement. Normal terminal results remain reopenable.

Browser projection intentionally withholds raw logs/tool output/config values,
expected bodies and injection evidence that may contain project secrets. Basic
phase/status/independent-verdict summaries remain available. It is NOT yet the
user's requested full detailed history. Missing evidence is explicit. Private
artifacts are not guaranteed secret-free; they are not a public artifact API.
No raw artifact download endpoint is exposed until field-level redaction and
access policy are reviewed. Full app/agent/model/image/dataset fingerprints,
every tool output, safe log
streaming, generic data reset/import and complete four-mode API remain work. A separate
experimental `korix compare` CLI now coordinates bounded fresh runs; see
comparison.md. It is not an API route or reproducibility proof.

## Checks and boundaries

Automated tests run real shared CLI lifecycle with a fake backend through the
HTTP handler, persistence, phase events and reopened history. Other tests cover
auth/origin/host/unknown fields, resource busy, idempotency/restart, cancellation,
missing results, missing cleanup, corrupt events, cross-process store locking
and raw evidence withheld. This is not Docker execution proof or production
security certification. Existing real-Docker gates are separate.

The source-derived contract is provisional version1alpha1. Frontend must use
current generated output/capabilities, not the earlier handover's planned routes
for import/prepare/validate/artifacts, which are not yet server endpoints.

## Structured evidence slice

Native/scripted agent runs now persist value-free `tool-actions.jsonl`: tool,
start/end, status, output byte count and timestamp. Recording failure blocks a
new action and fails the agent phase; it does not pretend an already applied
mutation was rolled back. `model-usage.json`, when a broker exists, records
attempted HTTP sends, provider-reported USD and cost completeness. HTTP/read/
transport failures mark cost unknown and stop further requests. These files
contain no arguments, prompts, replies or environment values. They do not
replace invoices or independent key-level spending limits.

Reopened API results include typed action rows and usage when available, plus
per-check index/pass/reason/weight/duration for each verdict. Check IDs/names,
raw detail and expected bodies remain withheld. Unknown reason text is withheld.
Missing model usage is absence of evidence, not a claim of zero cost.

Authenticated public model discovery is now available at /v1/providers,
/v1/models?provider=openrouter and /v1/credential-contract. See model-catalog.md.
Only OpenRouter public catalog implemented; key input/storage and other provider
adapters remain pending, all selectable_for_run flags false. This does not
change current model-run approval gates or enable model parameters in POST runs.

## Fault-time accepted-work checkpoint projection

Run detail and result include `fault_work_checkpoint` when the private result
contains it. This is independent pre-agent evidence, not repair success:
`verified`, `passed`, `symptom_present`; optional `functional` and `preservation`
with `passed`, `checks_count`, `infrastructure_errors`; optional `data` with
`verified`, `passed`, `tables_checked`; optional `runtime` with `checked`,
`passed`. Missing subresults stay absent, including failures before collection.
No check names, values, bodies, fixture digests, infra error text, runtime scope
or violation details are exposed by this projection. Failed checkpoint results
remain unscored. The history-list route stays summary-only; select a run for
the detail/result projection. Tests close and reopen the store before reading
history/detail/result. This is backend behavior, not a completed frontend.

Run result/detail may include `service_liveness` with only `verified`, `passed`
and `services_checked` (0..4). Stopped service identities stay private. A stopped
required service remains independent of functional/data/topology results and
can fail a run whose API checks pass. Unreadable state is unscored. Absence of
the field means no result was collected, not proof all services were running.

Run detail/result also expose optional `service_readiness`: only `verified`,
`passed`, and `services_checked` (0..4), never private unready service IDs or
error/endpoint details. Missing evidence remains absent. Private result files
retain the full selected evidence, including pre-restart readiness; this does
not make them safe to share. Readiness is independent final/restart evidence,
not a new API for observing arbitrary services.


## Explicit owned-project onboarding

The backend now supports discovery and explicit-profile registration for
operator-allowlisted local projects, followed by the same Start/history routes.
See [own-app API workflow](own-app-api.md) and the generated contract for routes,
operator configuration, restart behavior and limits. This does not enable public
uploads, code-only inference or model execution. Earlier statements limiting
Start to startup-preconfigured experiments are superseded for these admitted
private registrations; all execution and evidence boundaries remain in force.

## Point-in-time history export

GET `/v1/runs/{id}/export` returns an authenticated JSON attachment with version
`korix/history-export-v1alpha1`. Record and ordered events are read under one
store lock. It includes the same browser-safe result, per-check summaries,
value-free action rows, provider usage if present, phase/sample events, cleanup
state and explicit missing-evidence statements. There is no filesystem path or
arbitrary artifact selector. Unknown event payloads are omitted, not forwarded.
The response is `no-store` and uses the existing bearer/Host/Origin checks.

Coverage records whether the run was terminal at capture, whether a result
exists, event count/last sequence, omitted payload count and the recorded cleanup
state. Active exports are explicitly partial. Failed/cancelled runs remain
exportable; interrupted attempts retain unknown cleanup and no invented result.
Corrupt/torn/nonsequential events return409 rather than a deceptively complete
export. A downloaded export is a snapshot, not a live subscription.

Raw logs, prompts, tool arguments/output, hidden-check labels and source bytes
remain omitted. The export is not complete detailed history, reproducibility
proof, an invoice or evidence that every private artifact exists. Missing usage
is unknown, never zero. Tests cover actual cancel/reopen, restart-to-interrupted,
concurrent snapshots, all terminal states and corrupt/secret-bearing payloads.
The joined own-app API test exports successful and failed shared-runner history
after reopen with actual local Python; its Docker backend remains simulated.
