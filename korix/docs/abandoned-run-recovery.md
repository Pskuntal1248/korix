# Explicit abandoned-run runtime reconciliation

Every new CLI/API execution now creates an exclusive private `runtime-owner.json`
with a validated run ID before setup. A held local `.runtime.lock` prevents another
run or manual recovery from using that output while the controller is active.
Existing owner/evidence directories cannot be reused as fresh runs. OS process
exit releases the lock; no PID-age guessing or killing other controllers occurs.

```
korix recover-run --out PRIVATE_RUN_DIR
# Inspect the exact listed resources and copy its current plan.sha256:
korix recover-run --out PRIVATE_RUN_DIR --confirm PLAN_SHA256
```

Default inspection is read-only against Docker. It lists only containers,
networks and volumes matching BOTH `korix.run` and `korix.managed=true`, then
independently reads their selected ID/name/labels fields. No environment or
container logs are read. Unexpected ownership, identifiers, inventory size,
partial listing or missing owner evidence refuse recovery. An old run without
the owner file cannot be recovered by guessing from its directory name.

Apply requires the exact fresh inventory digest. Changed inventory invalidates
the prior digest. Immediately before each removal it rechecks the resource's
immutable ID/name and ownership. Container removal precedes network removal.
Images/build caches are never removed or pruned. Volumes and their app data are
retained by default. To intentionally destroy the selected run's data, inspect
again with `--delete-data`, then confirm THAT different digest with the same
flag. Even then a volume with any remaining container attachment is refused.
There is no blanket daemon cleanup, arbitrary resource selector or force-volume
option. Run this only for an output you own and after reviewing its plan.

`runtime-recovery.jsonl` is private, append-only and fsynced. A durable start and
per-resource removal intent precede effects. Failed intent prevents removal;
failed receipt stops further work and keeps the outcome uncertain. Final fresh
inventory must show selected runtime absence (and no volumes if deletion was
requested) before a verified event. A failed apply must be inspected anew,
never blindly retried. `inspect-run` reopens owner and recovery journal alongside
original incomplete evidence. Missing result/phase endings remain missing.

This is cleanup reconciliation, NOT automatic execution resumption, regrading,
transaction recovery, historical cleanup proof or modification of original run
results. API history can still show interrupted/unknown original cleanup: manual
recovery evidence is separate. Local evidence/labels are not tamper-proof. Locks
coordinate this installation on this output only, not all controllers sharing a
Docker daemon; concurrent external deletion/use can still race inspections.
Retained volumes and images may use disk until separately reviewed. A final
inventory is a point-in-time observation, not continuous assurance.

Tests kill an actual child controller process while its output lock and unmatched
setup start are present, confirm active recovery is refused, reopen after process
death, plan/apply simulated Docker removal, and reopen durable evidence without
creating a result. Additional tests cover stale plans, wrong ownership, unavailable
inventory, changed ownership after start, retained data, explicit data deletion,
attached volumes, removal no-op and evidence-sink failures. Docker commands and
resources are simulated; this adds NO actual daemon or live-model proof.

Source basis actually inspected: SREGym `run_artifacts.py` finalizes only after
runtime stop/reap; `service/container_runner.py` attempts bounded stop/removal.
Korix implements its own narrower explicit local reconciliation with fresh
inventory evidence, not SREGym deployment recovery or opaque artifact publication.

## Owner-confirmed API runtime absence after interruption

An interrupted API run still keeps its original `state: interrupted`, unknown
original cleanup and missing engine result. It is not resumed or turned into a
successful run. After inspecting/removing abandoned runtime through the explicit
local recovery flow above, the authenticated owner can separately review
`GET /v1/runs/{id}/runtime-reconciliation` and confirm its exact current digest
with `POST` to the same route, body `{"confirm_digest":"..."}`.

This API never removes a resource. It uses the recorded runtime owner bound to
the run ID and exclusive output lock, then independently inventories only exact
run+managed container/network/volume labels. Confirmation requires no containers
or networks. Volumes may remain; only their count is shown, not their data or
names. Stale inventory, wrong owner, active output, unknown Docker inventory or
remaining runtime refuses confirmation. No logs, environment or secrets are read.

A durable separate `runtime_reconciliation` receipt records current absence and
retained-volume count. It does not replace original cleanup or grade, verify
backing rows, authorize a write retry or resume an agent/source deployment.
New API runs remain blocked by interrupted attempts without this confirmation.
Each future start freshly rechecks every confirmed interrupted run's runtime
absence; reappeared resources or an unavailable daemon block the new run. Old
idempotency keys still return the interrupted attempt, never execute it again.
An API restart retains the reconciliation receipt. This is this service's local
coordination, not a daemon-wide lock or continuous absence guarantee; resources
can change between observations, and unlabelled foreign resources are outside it.

Validation kills an actual child API execution while it holds history/output
locks, reopens it as interrupted, refuses unconfirmed/stale/reappeared/unknown
runtime, confirms simulated Docker absence, starts a fresh distinct run and
reopens the unchanged interrupted history/receipt. Docker inventory is simulated;
this is not proof of real container cleanup after a controller crash.
