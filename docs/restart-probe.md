# Opt-in repair restart probe

A first successful response is not proof a repair survives restarting its
process. A scenario may opt in to `restartProbe: [db]` (up to four unique declared
services; single runtime uses app). Resilience/no-agent mode refuses this option.
Unknown targets fail admission before runtime effects. The default is unchanged.

After the ordinary final hidden grading passes, the controller restarts each
selected service with its CURRENT config, pinned image and run volumes, not a
baseline reset or rebuild. Then it repeats the same independent direct data,
selected runtime projection, hidden functional checks and optional sampled
workload. No new agent action is accepted after submit. The restart uses the
normal controlled backend operation, not arbitrary commands or network access.
A completed check/data/topology regression is scored repair_not_restart_resistant.
Unknown restart/observation state is unscored, never guessed successful. Existing
teardown still runs. Each restart and regrade stage uses the scenario grade limit.

Result restart_probe preserves requested and confirmed restarted service IDs,
verified/passed plus pre-probe functional/data/topology/workload evidence. The
ordinary final fields hold the after-probe evidence once regrading completes.
An incomplete probe keeps verified false; no missing stage becomes a pass.
No exact actor attribution is made for observed changes. A timeout/failed
readiness inside restart remains unverifiable, not a guessed data-loss finding.

The native-port authored scenario now selects db. Its joined local test actually
kills/relaunches the fixture DB process with current config and the same SQLite
file, reruns functional/direct checks and retains successful probe evidence.
Shared-runner tests distinguish durable success, an initially good temporary
repair that regresses on restart, unknown restart and already-failed repair
(which is never restarted). Admission/bounds negatives are covered. Docker
commands and provider decisions remain simulated. The optional native-port Docker
gate now requires restart evidence too; it compiled, not executed here.

Source guide inspected: SREGym DataPlaneProgressOracle checks valid pipeline
progress again after deleting/replacing its consumer. Korix implements only this
explicit restart-and-recheck mechanism, NOT Kafka source/output integrity,
acknowledged transactions, consumer offsets or replacement identity. Restart
probes are disruptive TEST actions chosen by the operator, never a promise that
restarting arbitrary production services is safe. This does not establish
continuous availability, full durability or SREGym parity.
