# Declared JSON file config repair

The own-app graph runtime can seed and edit one explicit flat non-secret JSON
config file in a separate run-owned volume. This is a bounded config mechanism,
not arbitrary project-file editing, source repair, shell access or rebuild.

`test/multiservice/file-config-scenario.yaml` declares the service, volume,
root filename and initial key/value map. Its database uses another volume.
`config_failure` with `source: file` and `file: declared-json` selects only that
declaration. It must change an existing key. The fixed helper confirms the
original values before injection and reads back the result. No host path is
read. A config volume cannot be shared with another service.

`set_service_config(service, key, value)` is a native tool in the Python graph,
broker and gateway. Both `allowedServices` and `serviceConfigKeys` must grant
the selected service/key. The tool cannot select a path, script or new key.
Credential-looking names and bounded-literal checks match explicit environment
config; they do not detect every secret hidden in ordinary strings. Use test
values only. Tool trace retention withholds the supplied value. Scenarios
remain private test inputs, not safe-to-share secret stores.

The controller uses a fixed no-network, read-only-root helper with only the
config volume writable. Volume labels, helper image identity and cleanup are
checked. Seed requires an unattached empty volume. Reads refuse symlinks,
nonregular/multilink files, duplicate/extra keys and malformed JSON. Updates
use an exclusive sibling, atomic replacement, fsync and full readback. A
preexisting write sibling fails closed. JSON is bounded to 64 KiB. Config
admission includes sorted declared keys and a digest, not the values.

Before the agent, the config projection permits only confirmed injected key
changes. Final grading requires all declared config values restored, in
addition to app topology, dependent operation and direct SQLite data checks.
The restart probe restarts the declared dependency and repeats grading.
This is not a general file integrity monitor or protection against hostile
app code racing writes; imported trusted code and volume-root constraints
remain necessary.

## Evidence

The local test runs actual Python HTTP API -> native TCP dependency -> SQLite,
the fixed JSON/SQLite helpers and Python LangGraph through a scripted provider.
It confirms fault manifestation, native key repair, operation/data preservation
and dependency process restart. Repeated fresh runs, no/wrong repair, unrelated
config changes and data corruption are negative cases. Docker lifecycle,
volume ownership and container image replies are simulated in that test.

The optional real-Docker FileConfig CLI gate is compiled, not executed here.
Only an older synthetic multiservice case has a real-Docker success record.
No external model, paid calls or new runtime proof is implied. This narrow
own-app mechanism does not establish mode1 completion or SREGym parity.

## Incident-library route

Pinned authored recipe `dependency-json-config-invalid` version `1` compiles
an explicit nonprimary service/key/value binding to the same file fault and
shared lifecycle, not another injector. It requires matching `allowedServices`,
`serviceConfigKeys`, status/config-repair/submit tools and a hidden expected
operation. The template `test/multiservice/json-incident-scenario.yaml` combines
that route with acknowledged app writes and restart verification. The native
actual-process test keeps the requested `incident_library` mode and includes
the same false-ack, data-loss and bad-repair negatives.
Docker lifecycle/image replies and the provider are still fake.

This recipe is inspired by the configuration-drift family inspected in
SREGym `configmap_drift.py` at 53c03e673fbddc97cd285755f9b37957f9ae6d94.
It changes a value in declared flat JSON, not a Kubernetes ConfigMap key
deletion, HotelReservation reproduction, root-cause score or new postmortem
implementation. Hidden fault key/value are not copied into the agent task.

## Missing-key drift

`config_key_missing` removes one explicitly declared non-secret JSON key and
confirms its absence. Only `params: {key: NAME}` is admitted; no caller path,
file deletion, arbitrary JSON patch or extra parameter is accepted. An already
missing key is not a successful injection. The controller records the exact
missing key as a fault-only projection exception. Missing unrelated keys or
extra/malformed fields still fail closed. Native `set_service_config` can put
back only an original declared and granted key, preserving other present keys.
Final grading requires the complete original declared projection.

`missing-config-scenario.yaml` joins this fault to real local HTTP/TCP/SQLite
accepted writes, diagnosis, native repair and restart. Missing/wrong repair,
wrong/missing diagnosis, missing unrelated config keys, false acknowledgment
and original/accepted data loss are negative cases. Docker lifecycle/volume/
image replies and model responses remain fake; the real-Docker CLI gate only
compiles here. The consulted SREGym `configmap_drift.py` and
`missing_cm_key_mitigation.py` remove and grade required configuration keys.
Korix implements that bounded causal shape in its own JSON volume, not their
Kubernetes ConfigMap, HotelReservation application or full oracle/workload.
