# Retained source candidate after interruption

A controller dying during source repair must not make partial source or an
unconfirmed image look complete. This is read-only recovery assessment and
crash-safe source publication, not automatic model/agent/runtime resumption.

Initial source materialization now writes a private sibling `.source-stage-*`
directory. It verifies selected input hashes, fsyncs each file and nested
directory, verifies the complete staged plan, then renames it to the final
`source-candidate` and fsyncs its parent. Cancellation never publishes a partial
candidate. Existing candidate work is refused, never overwritten. A killed
writer may leave staging evidence. It is not a usable candidate and is not
silently deleted or promoted by inspection. Ordinary error paths remove their
own staging directory. This is local filesystem crash protection, not a claim
about disk hardware or whole-host power-loss recovery.

`inspect-run --out DIR` now uses `run-contract.json` and `source-repair.jsonl`
to return a separate `source_recovery` assessment. It validates event order,
sequence numbers and snapshot/edit/build/deploy receipts. It independently
checks current candidate selected bytes against the last recorded source digest
and original immutable inputs. It classifies retained candidate, interrupted
snapshot, interrupted edit/build/deploy, missing candidate, immutable-input drift
and changed-without-receipt. It reports staging-directory count, pending stage,
confirmed deployment count and verification booleans without source contents.

A known build error before deployment now records `fault_build_aborted` or
`repair_build_aborted`, allowing later candidate attempts without conflating
that handled error with controller death. A missing deployment receipt remains
uncertain even if a container might have started. Unordered, forged-shape or
unreadable evidence fails inspection; it never supplies permission or a success
result. Unknown journal stages are not ignored.

The report always sets `resume_allowed: false`. A recorded candidate still
requires independent current runtime reconciliation, using the existing
explicit [recover-run](abandoned-run-recovery.md) inventory/confirmation flow
when abandoned resources remain. No model session resumes, no image redeploys,
no candidate is copied back to original source, and no prior grade or terminal
history changes. Retained candidate/journal stay available locally to inspect
before a fresh run or deliberate source extraction. General resume, automatic
roll-back/roll-forward and staging salvage remain open.

Validation includes an actual killed snapshot-writer process, cancelled copy,
refused overwrite, immutable/unreceipted edits and pending deployment with no
fabricated result. Production authenticated graph source API/history tests
reopen candidate/journal assessments after stable, wrong-repair, unstable and
cancelled runs. Native actual Python app/SQLite/source repair checks pass with
simulated Docker/provider replies. No new real Docker, model or full host-death
recovery proof is claimed.

## Accepted-write interruption assessment

When `run-contract.json` records acknowledged work, `inspect-run` also emits
`acknowledged_recovery`. It validates the recorded row count and fixture digest,
strict intent/ACK pairing, sequence, request digest and receipt timestamps. An
unmatched durable intent is `request_outcome_uncertain`: the write may already
have committed even though no ACK receipt exists. Inspection never sends a POST,
retries a write, resumes an agent or changes the old verdict. Both `retry_allowed`
and `resume_allowed` are always false.

A prefix of paired receipts is `partial_receipts_backing_unverified`; a complete
journal is `receipts_complete_backing_unverified`. Even a complete journal proves
only recorded transport receipts, not current backing rows, transaction durability
or a passing run. `backing_data_verified` remains false. An empty journal is
`not_started`; absence is not a claim about unrecorded external work. Shape/order
mismatch fails inspection instead of manufacturing a receipt. Raw local journals
remain private evidence, not permission or tamper-proof records.

A test kills an actual child after its request intent is fsynced, reopens that
journal without changing it, requires uncertain/no-retry status, and verifies no
result was created. It does not claim to kill a real Docker controller mid-commit.
The production Node graph API path reopens complete synced receipts through the
same assessment after passed/failed/cancelled/unstable execution. Reconciliation
of current database rows, runtime cleanup and explicit future execution remain
separate; there is no automatic salvage or replay.
