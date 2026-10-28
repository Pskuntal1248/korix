# Declared dependency CPU quota reduction

SREGym CpuThrottling calibrates burst throttling on a service, preserves required
deployments and checks its resource repair. Korix implements a smaller explicit
Docker mechanism: `cpu_quota` reduces the NanoCpus limit on one declared nonprimary
dependency. It is not Kubernetes, calibrated cgroup throttling, CPU usage telemetry
or a blanket resource-fault adapter. Memory/PIDs/disk faults remain unsupported.

```yaml
faults:
- id: restricted-cpu
  type: cpu_quota
  target: db
  params: {cpu: "0.05"}
  expect: [read-operation]
```

Only cpu (0.01..64, max two decimal places) is accepted, and it must be LESS than
the admitted original service quota. Single/primary targets and combined faults
on that target are rejected. Runtime requires original selected quota inspection,
current ownership labels on container and run network, bounded Docker update and
matching post-update inspection. Failed/no-op/unreadable confirmation cannot be
Applied. No host cgroup/filesystem manipulation, privileged helper or unlimited
CPU is involved. Operator policy cannot be expanded by a scenario or agent.

The agent needs restore_service_cpu plus allowedServices. It takes ONLY service,
never a quota or other resources; it restores exactly the admitted original
quota after a confirmed injection. Before agent handoff only that injected
NanoCpus value is an allowed projection difference; memory/image/network/mount
and other fields stay strict. Final grading always compares original topology,
including original CPU. App check and independent DB constraints remain required.
Concurrent same-target config/recreate/fault combinations are unsupported.

Hidden HTTP checks may specify maxElapsed (positive up to30s), measuring the
whole individual attempt including selected-service observation and body read.
A correct200/content reply after that bound fails elapsed_exceeded. This is one
sample elapsed time, NOT percentile latency, CPU attribution or a production SLO.
Parent phase cancellation remains unscored; timing is not used to turn a cancelled
request into a confirmed application symptom.

The synthetic CPU fixture adds40ms process CPU work per record read and a500ms
operation bound; a0.05-core quota is expected to affect the operation, but the
runner still independently demands the symptom. The local joined test uses
actual API/TCP SQLite DB/native Python agent and a loopback proxy adding delay
to SIMULATE quota effect. CPU quota/ownership/image/volume responses are FAKE;
no real CPU throttling occurred locally. Two repairs/no repair/data corruption/
allowed new row/missing original assertions plus quota/no-op/scope/latency tests
pass. No Docker runtime/calibration/real cgroup claim follows.

Optional TestLiveNativeCPUQuotaCLI requires two fresh actual Docker deployments,
confirmed quota/symptom, native restore, direct DB/topology and cleanup evidence.
It compiled, not executed here; the latency thresholds may need source-grounded
calibration on a real target and must not be weakened merely to pass. Same earlier
single synthetic real-runtime record remains. No paid model is involved.

Source inspected at SREGym53c03e: conductor/problems/cpu_throttling.py and
conductor/oracles/cpu_throttling_mitigation.py under sregym/. No reproduction,
complete resource catalog or SREGym parity is claimed.
