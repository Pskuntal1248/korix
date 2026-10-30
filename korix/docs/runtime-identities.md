# Observed runtime image identities

Mode1 runtime evidence now records the actual local Docker image ID for each
started app service, observer relay and executed SQLite seed helper, and the image ID selected after building
the agent. `runtime-images.json` is controller-owned mode0600 evidence reopened
by `inspect-run`. It includes role/service, requested image reference and observed
local ID. A failed/incomplete setup can leave an empty/partial list; this is NOT
proof all expected components ran. Missing evidence is never filled with a tag.

After initial app creation, its base/current specs use the observed immutable
local image ID, not the original mutable tag. Config injection, environment
repair and reset therefore cannot silently select different bytes if that tag
moves during the run. The agent is also started using its selected local image
ID. Unavailable or malformed identity fails setup and leaves the run unscored.
The controller queries only the selected image-ID field, not image/container
config or environment. A persistence error leaves the run unscored.

This is a narrower guarantee than full reproducibility. The first app run still
uses its requested reference; recording states which image was actually used.
Different runs may resolve a mutable tag differently. Local image IDs are not
registry manifest digests, source hashes, SBOMs, signed build provenance or a
proof of deterministic builds. Dockerfile dependencies, package installation,
architecture and daemon versions remain outside this artifact. The one-shot
SQLite seed helper remains until image-ID inspection and explicit removal after
execution. Any helper execution/identity/removal failure refuses seed success;
label-scoped run teardown remains the fallback. Helper/observer images are
observed and now same-run local-ID pinned as described below, not cross-run digest-pinned.
No arbitrary project files, credential values or model keys are read to create
this evidence. Declaration fingerprints remain declaration-only.

SREGym's `sregym/service/container_runner.py` pins its default agent image using
an image digest and versioned source tag. Korix rebuilds a smaller local-ID
boundary rather than claiming the same deployment/build reproducibility.

Automated tests cover strict64-hex local-ID parsing, inspect failures, agent
selection, immutable app specs, two config/reset recreations using the same ID,
partial evidence, seed-helper failure paths and private reopen. They use fake Docker plus the existing
local controller/native-agent gates. This new path has no real-Docker proof here.

## Same-run fixed helper pin

The first actually observed fixed Python helper supplies one immutable local
image ID for all later fixed config, seed, direct-data-oracle, SQLite-recovery
and observer containers in that run. They share the fixed Python helper image.
Later helper runs use that ID, not the mutable tag, and inspect their actual
image afterward. A missing, malformed or changed helper identity latches an
unscored evidence failure. The next helper cannot run after that latch; ignoring
a tool error and submitting a healthy app cannot restore a score. Observed
identities, including a conflicting ID, remain private runtime-image evidence.
The first launch still uses the requested reference; it is recorded, not
retroactively made registry-pinned. A new run resolves its own first helper.

This strengthens same-run oracle consistency, not cross-run reproducibility,
Dockerfile/source/package pinning, deterministic builds or hostile-code safety.
Tests cover first ID selection, subsequent immutable helper arguments, malformed,
missing and changed IDs, plus an actual local Python/LangGraph/HTTP/TCP/SQLite
repair which deliberately ignores a simulated helper identity error and still
must end unscored. Docker/provider responses remain simulated, not new actual
Docker or model-quality evidence.

Rechecked owning SREGym `sregym/service/container_runner.py` at
`1793a738a9a9113ae7d44f9659970cac5cb2a66f`: its default agent reference still
includes a source tag and registry digest. This Korix change is a smaller local
helper consistency rule, not equivalent digest-pinned deployment.


Agent startup now waits up to5seconds for Docker's explicit not-yet-created
container response before image readback. Starting the host Docker CLI is not
proof that the daemon created its container. Only explicit missing-container
errors retry. Permission/connection/malformed responses stop immediately; a real
immutable image mismatch also stops, with no gateway request served first.
This does not normalize image indexes into platform image IDs, accept tags, or
remove identity verification. Real Docker acceptance is still required.
