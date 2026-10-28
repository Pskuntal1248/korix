# Explicit source to prepared single-app build

A trusted local owner no longer has to write an app Dockerfile for the bounded
single-app route. The backend can generate one from explicit choices, copy only
selected source files into a private snapshot, and register that snapshot through
the same own-app onboarding/run/history flow. This is not arbitrary-repo inference
or a hosted hostile-build sandbox.

`POST /v1/source-plan` accepts `project_id` and a `source` spec. The project ID
must be operator-allowlisted. The spec contains:

```json
{
  "base_image": "python:3.12-slim",
  "files": ["requirements.txt", "server.py"],
  "fixture_files": ["broken.py"],
  "install": [["python", "-m", "pip", "install", "-r", "requirements.txt"]],
  "command": ["python", "server.py"],
  "port": 8080,
  "agent_context": "agent",
  "agent_files": ["agent/Dockerfile", "agent/agent.py"]
}
```

These are examples, not defaults or a recommendation to run unreviewed installs.
The owner selects the base image, install/start argv, port and file list; nothing
is guessed from language manifests. Preparation executes no build, source,
package manager or agent. It returns the exact generated Dockerfile, selected
file sizes/hashes, limitations and a content-derived digest for review.

After review, send `POST /v1/onboarding` with the same `source`, the exact digest
as `confirm_source_digest`, and the structured `profile`. Its single build must
select `context: app`, the matching port, and the agent build `context: agent`.
The other normal fields are still required: pinned incident/symptom, explicit
readiness, agent/tool grants, real business and unrelated preservation checks,
and limits. The generated-source route is single-app only, without graph config/data
volumes. Existing policy-admitted graphs can separately use [confirmed project
snapshots](project-snapshots.md), preserving explicit reviewed files and metadata
instead of generating a Compose setup. API models remain blocked.

Registration rechecks the digest and copies only selected regular files into
separate private app/agent contexts. There is no implicit COPY of the repository.
App COPY instructions name exact files, and the generated Dockerfile uses JSON
argv for explicit install/start commands. Standard secret/output names, path
traversal, wildcards, symlinks and files over the bounds are rejected before copy.
Bounds:256 total files,8MiB per file,32MiB total,8install argv sequences.
Filename filters are not credential detection: an owner can put a secret in any
ordinary source file. Select only reviewed non-secret inputs. Package/install
scripts and base images are executable code under the existing trusted-local
build boundary, not safely isolated hostile submissions.

The registration retains the selected source digest and verifies the private
snapshot before execution and reopening. Original source changes need a new
plan/digest to register; they do not mutate an already prepared snapshot. This
freezes selected bytes only. Mutable base image tags, package resolution,
external build inputs and reproducible deployment remain unsolved. Snapshot
publication now stages/fsyncs/verifies before atomic rename as described below;
whole-host power-loss/registration transactions remain incomplete.

The joined API test now goes from source-plan review/confirmation to source
snapshot registration, shared runner, actual local HTTP fault/repair and reopened
registration. With KORIX_NATIVE_PYTHON, an actual local Python scripted gateway
agent performs repair. Missing confirmation and changed-source digest are
rejected. Source/symlink/secret-name/argv tests also run. Docker builds/lifecycle
are simulated, so this does not prove the generated example app deploys on real
Docker or a model can diagnose it.

SREGym's explicit application metadata/deploy/workload split remains the reference
for the surrounding lifecycle. This preparation/confirmation/snapshot product
flow is Korix's own implementation, not copied upstream deployment code.

## Source repair from the confirmed snapshot

Optional `fixture_files` are explicit non-secret incident inputs, under the same
path/file/total bounds and digest confirmation as source/agent files. They are
copied to private `fixtures/<path>` in the registered snapshot, never included
in the generated Dockerfile or app build context. Source/agent/fixture file lists
must not overlap. They are not automatic discovered faults or arbitrary uploads.
Omit this field when no fixture is needed.

For `source-behavior-regression`, select the replacement in `fixture_files`, bind
incident `value: fixtures/broken.py`, and opt into the existing source contract,
for example `single.source: {inputs: [Dockerfile, server.py], editable:
[server.py]}`. Include every generated COPY input in `inputs` (requirements files
included), within the smaller source-repair limits. The private candidate copies
only that allowlist, keeping the fixture outside agent source reads/builds.
Do not put a hidden replacement fixture into app `files`: doing so generates an
app COPY dependency and would require shipping it to the candidate build.

The joined API test covers source-plan, required digest confirmation, registration,
source repair, passed/failed/cancelled results, export/reopen and preserved
registration snapshot. Changed original fixture/source requires fresh confirmation;
existing snapshots stay unchanged. Its build/backend effects are simulated. The
separate production-backend native test uses the generated snapshot/Dockerfile,
checks all generated COPY inputs exist in candidate context and confirms fixture
exclusion, runs actual Python app/LangGraph repair and restart regrade, with
simulated Docker/provider replies. No real generated-image build is proven.

The selected-source route is also exercised with an actual dependency-free Node
HTTP app using `command: [node, server.js]` and selected immutable `records.json`.
Its native repair and production API/history evidence remain simulated at the
Docker/provider layer. See [explicit Node compatibility](node-source-compatibility.md).


## Interrupted preparation and exact snapshot closure

Prepared digest snapshots are now built in private sibling staging directories,
with selected file fsync, complete hash verification, directory fsync and atomic
publication to the digest destination. An actual killed-copy process leaves no
partial published digest path. A new attempt with the same approved digest can
complete without adopting or deleting the abandoned staging directory. Normal
error/cancel paths remove their own staging. Existing published snapshots are
refused for overwrite. The existing API reuses a verified snapshot.

Snapshot verification now rejects unselected files and symlinks anywhere in app,
agent or fixture trees, with a bounded traversal. Hashing selected files alone
would miss an unexpected build/agent input. Reopen and execution recheck the
same exact file closure. If an extra file appears, restored registration is
disabled and an already bound execution refuses effects until fresh valid input
is supplied. No automatic source execution, repair, salvage or cleanup occurs.

Killed-writer/same-digest retry, cancelled copy, retained-work refusal and extra
app/agent/fixture/symlink negatives run locally. The production Node confirmed-
source API lifecycle now starts with abandoned staging, verifies successful
registration/history, then verifies added agent input disables reopen and stale
execution. Real Node/Python components run; Docker replies remain simulated.
Test boot markers are outside the source snapshot, as runtime output should be.
This closes partial prepared-directory publication and extra-file blind spots,
not complete registration/whole-host crash recovery or automatic resume.
