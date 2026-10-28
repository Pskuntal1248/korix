# Runtime topology preservation oracle

A healthy HTTP reply is not enough if recovery removes a required component or
changes the app's runtime boundary. Docker mode1 now records a controller-only
selected projection immediately after setup, independently rechecks it before
fault injection and at final grading, and includes `runtime_invariants` in the
recorded engine result. It checks every declared graph app service, not just the
primary HTTP target. No agent tool can write or choose this baseline.

The projection compares actual image ID, memory/CPU/PID limits, read-only and
privileged settings, added/dropped capabilities, security options, tmpfs,
network mode/attachments and volume mount type/name/destination/read-write.
Environment values are intentionally excluded: config fault injection and
repair must remain possible. Running state and dynamic IP/host ports are also
excluded because restart/recreation can legitimately change them; functional
checks still decide whether the app runs and serves correct data.

A changed projection prevents a pass even if independent HTTP/data checks
recover. The result is a scored app violation, not an assertion that a particular
actor caused it. An unreadable/malformed/missing projection is an environment
failure and unscored, never a fabricated violation. Baseline mismatch before
fault injection is unscored too. Teardown still runs in every case.

This is a selected topology oracle, not complete forbidden-fix detection or
proof of security. It compares setup to grade, not all intermediate moments;
it does not inspect helper topology, network rules, labels/ownership changes,
actual volume contents, runtime exec edits, host state, arbitrary extra
containers, process identity, complete Docker settings or application semantics.
It does not prove setup matched every intended security declaration. Those
checks and continuous monitoring remain open. Snapshot fields stay controller
memory only; the result holds booleans/scope/stable violation codes, not env,
host source paths or raw Docker inspect output. Private image evidence remains
separate. Backends without this optional oracle report no invariant verdict,
not implicit success.

SREGym's HPA mitigation oracle rejects deleting the required HPA even when a
Deployment becomes healthy; its rolling-update oracle also tests strategy and
availability rather than only steady-state health. Korix implements this
smaller Docker projection boundary, not Kubernetes/HPA/rollout parity.

Automated tests show healthy HTTP repair rejected on changed topology,
unreadable state unscored, config-env repair accepted, ordering normalization,
strict malformed/oversize refusal and teardown on all paths. Tests use fake
Docker and actual local HTTP; new real-Docker invariant checks are unverified.
