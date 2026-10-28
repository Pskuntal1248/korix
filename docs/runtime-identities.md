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
observed, not cross-run digest-pinned.
No arbitrary project files, credential values or model keys are read to create
this evidence. Declaration fingerprints remain declaration-only.

SREGym's `sregym/service/container_runner.py` pins its default agent image using
an image digest and versioned source tag. Korix rebuilds a smaller local-ID
boundary rather than claiming the same deployment/build reproducibility.

Automated tests cover strict64-hex local-ID parsing, inspect failures, agent
selection, immutable app specs, two config/reset recreations using the same ID,
partial evidence, seed-helper failure paths and private reopen. They use fake Docker plus the existing
local controller/native-agent gates. This new path has no real-Docker proof here.
