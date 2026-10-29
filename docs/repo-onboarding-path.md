# Repo-first onboarding path

Status: the path is joined end to end in code - proposal, confirmed
execution (`korix bootstrap`, production path sharing the `korix run`
engine), and a non-executing data plan (`korix data-plan`). The live middle
(build, baseline, measurement) is wired but has run only against fake
backends in tests; no real-Docker execution, measured profile, or generated
data exists yet. The four claims below are separate; none implies another.

1. **Proposal** (`korix infer`, `korix assess`). Reads the repository and
   produces an evidence-backed runnable-setup proposal with explicit
   questions. Never executes anything. An existing Dockerfile is inspected
   for safety findings, not trusted. Implemented, fixture tested.
   `korix infer --emit-profile` translates a confirmed proposal into the
   application-facing onboarding profile YAML (operator-supplied name,
   context, port/readiness answers, editable list; unresolved blocking
   questions refuse emission). It emits app setup only - incident, agent,
   checks and preservation sections stay operator-authored, and Compile
   rejects the profile until they are present.
2. **Confirmed preparation** (existing `korix source-plan` route). The owner
   confirms the proposed choices; the confirmed spec's digest is reviewed
   before any build. Implemented previously.
3. **Live validation** (`korix bootstrap`, implemented; real-Docker run
   pending). Confirmed execution: the owner reviews `korix assess` output
   and confirms the printed proposal digest; bootstrap refuses on a digest
   mismatch, unresolved blocking questions, or a host that fails the
   operator-declared envelope. It builds the image, starts the container,
   waits readiness, and exercises the one operator-confirmed business
   operation as bounded spanning traffic - the load window measures
   exercised traffic, not a timed wait. Execution shares the `korix run`
   engine (same admission, backend, runner, evidence, exit codes) through a
   first-class `baseline` scenario mode: no fault, no agent. Only a real
   run on Docker proves the generated setup works; a dockerlive-gated CLI
   test exists but has never executed.
4. **Measurement and admission** (`internal/capacity`). The live validation
   run records the measured profile candidate (per-service idle/load/peak
   docker stats working set - never RSS - CPU p95, build peak), bound to
   the exact app-setup and workload digests and persisted as bootstrap.json.
   `korix profile-promote` promotes a passed candidate to a measured
   profile (fail-closed: unknowns/stale/unprobed host refuse; agent and
   image bounds are operator-declared and labeled). Scored runs are
   admitted only against such a profile under an explicit operator
   `scored_admission` policy (digest-bound app+workload, freshness budget,
   live host match, `PreflightScored`), enforced in `admission.Compile`;
   a first unmeasured run is measurement-only under an operator-declared
   provisional envelope (`AdmitMeasurement`). The daemon ceiling is not
   available capacity; usage is probed at admission; Docker Desktop VM disk
   is not host disk; unknowns are inconclusive, never passes. Single-app
   runs cannot yet clear the exclusive-experiment pressure unknown (their
   container caps are fixed defaults, not the requirement) and are refused
   when a policy relies on it.

Synthetic data (`korix data-plan`, non-executing): `internal/schemadisc`
parses discovered DDL text into a table/column/foreign-key descriptor,
recording UNIQUE/CHECK/unparsed constraint text instead of dropping it
(constraints declared outside CREATE TABLE bodies are invisible - their
absence proves nothing). `internal/datagen` maps the descriptor into a
fail-closed Mockaroo plan: the only automatic relationship mapping is a
single integer primary key on a fresh empty parent (Row Number) with a
NOT NULL foreign key drawn over that range; every other shape - composite
or natural keys, missing parents, self/nullable/cyclic references,
unmodeled constraints - is a named blocker and no request set is emitted.
Each table carries machine-checkable preconditions (empty target,
owner-confirmed surrogate key) that the loader enforces:
`korix data-load --plan P --rows R --db DB --confirm-surrogate-keys`
validates a reviewed plan against its generated rows fail-closed and
applies inside one sqlite transaction (PRAGMA foreign_keys=ON, rollback
on any failure including constraint violations) after a per-table
empty-target re-check. Scope is SQLite-only local execution against an
existing empty database file; it never creates databases and never
targets a live/app/private database. Verified at contract level against
real temp databases only; nothing generated or uploaded. Generation would use the user's own Mockaroo key
(BYOK, supplied out of band, never stored or read by the repo) with inline
request bodies - which still disclose table/column names and types, so
execution needs explicit owner approval naming the exact payload. No
upload, generation, or key read has ever happened.
