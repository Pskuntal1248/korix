# Bounded repair stability

An optional `stability: {samples: 3, interval: 1s}` in a Scenario or own-app
onboarding profile repeats independent evidence after the initial successful
repair grade and any declared restart/regrade. A repaired response once is not
proof that a dependency stays ready or its data remains intact.

The owner selects2..10 samples at1..5-second spacing, with at most20 seconds
total spacing. The first sample runs immediately; spacing starts after each
sample finishes. The existing grade limit separately bounds this whole phase
and must exceed spacing. Slow checks/helpers can still exhaust it and produce
unscored evidence, never a successful shorter window. This is opt-in repair-mode
behavior. No extra model tools, package installation, fault or service choice.

Every sample rechecks all authored checks once, without their per-check sustain
retries, plus available independent all-service liveness/readiness, direct seeded
data and selected runtime invariants. Missing optional backend oracles are
explicitly marked unchecked. Declared data cannot silently omit its oracle.
The window runs only after a passing repair/restart; an initially failed repair
does not become a stability test. It stops on the first confirmed regression.

`repair_not_stable` is a scored application constraint failure, without attributing
the cause to the agent. Evidence loss, uncertain helper/inspection results,
phase timeout or cancellation is unscored and keeps partial evidence. Earlier
successful repair/restart verdicts remain separate from this later finding;
overall repair_passed is false if the window does not pass. Diagnosis remains
separate and is applied after this repair evidence.

Private results include per-sample boolean/check-count rows, no app values,
source contents or hidden check labels. Each completed sample has a durable,
value-free `repair-stability-sample` ledger row before it counts. Result/history
and `inspect-run` reopen the report. Authenticated API result/export expose only
planned/sample counts and verified/passed booleans, never rows or private data.

Validation uses production source/graph backends with actual trusted Python
API/TCP dependency/SQLite/native LangGraph processes and simulated Docker/provider
replies. It catches late backing-data corruption, unrelated-service runtime drift
and dependency unready after an initially passing restart. Joined authenticated
API/shared-runner/history tests cover stable, late-runtime-regression and
mid-window cancellation with a real scripted Python protocol peer. Controller
negatives cover HTTP, liveness/readiness, data/runtime, missing evidence,
ledger failure and deadlines. No new real Docker or external-model proof.

Reference inspected: SREGym's sustained readiness oracle distinguishes initial
readiness failure from later readiness regression:
https://github.com/SREGym/SREGym/blob/main/sregym/conductor/oracles/sustained_readiness.py
Korix implements its own bounded multi-oracle repair check. This is sampled
observation, not continuous availability, SLO statistics, stress traffic, general
transaction durability, Kubernetes pod readiness or SREGym parity. It cannot
prove what happens between samples or after the selected window.
