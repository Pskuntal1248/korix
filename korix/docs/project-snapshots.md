# Confirmed existing-project graph snapshots

The generated single-app source route and the existing Compose graph route remain
separate. An explicitly selected existing graph can now be frozen into a private
project snapshot before registration, without generating or executing Compose,
Dockerfiles, package installs or source code during preparation.

`POST /v1/project-plan` accepts `project_id` plus `project_snapshot: {files: [...]}`.
The project is operator-allowlisted. Select every reviewed relative input needed
by the existing Compose file, app build contexts, agent, data/config fixtures and
incident replacement. The response lists exact selected hashes/sizes and a digest.
No recursive default, missing-file inference or implicit repository COPY occurs.

After review, `POST /v1/onboarding` accepts the same selection, its exact
`confirm_project_digest`, and the normal explicit graph profile. This cannot be
combined with generated `source` preparation. The profile must name existing
Compose and primary service, and the operator must still supply runtime policy.
The policy is read outside the copied project and bound independently; selecting
a policy-looking file in the snapshot never grants its contents authority.

Selected paths are preserved so existing reviewed relative Compose build/fixture
references remain valid. The normal narrow graph compiler/admission still runs
against the snapshot, with the original operator policy. Missing required inputs,
unsupported Compose/resource choices and changed policy fail explicitly. The
snapshot does not broaden what may execute or make imported projects safe.
API model execution remains disabled.

Snapshots stage selected regular files privately, fsync files/directories, verify
exact closure, atomically publish a digest directory and fsync its parent. A
killed copy leaves staging, not a runnable partial final snapshot; the same
confirmed digest can be retried without adopting/removing prior staging. Existing
snapshots cannot be overwritten. Source changes before copy require a fresh plan
and confirmation. Later original-source changes do not change the snapshot.
Reopen and each execution recheck exact selected bytes/file closure and operator
policy. Unexpected build/agent inputs or symlinks disable stale registration/start.

Bounds match the explicit source selection: 256 files, 8MiB each, 32MiB total and
1024 traversal entries. Standard secret/output names and symlink traversal are
refused. Filename filtering is not secret detection; review selected contents.
Private snapshot paths/contents are not exposed by run result/export.

The joined authenticated test selects a real Python HTTP -> Node TCP/SQLite graph,
confirms its project digest, registers and executes the production shared graph
source backend, preserves accepted rows through source repair/restart/stability,
exports/reopens passed/failed/cancelled/unstable history, and checks exact-closure
refusal. Changing original source/replacement after registration does not affect
it. Node/Python processes are actual; Docker/provider decisions are simulated.
There is no new real Docker, model competence or hostile-build isolation proof.
Base-image tags, package resolution, undeclared network build inputs, build
reproducibility, registration transactions and whole-host power-loss recovery
remain open. Frozen files are not a reproducible deployment or general importer.
