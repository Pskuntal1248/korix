# Mode1 checkpoint, not parity

Mode1 and its shared engine are the priority. Benchmarking and the other modes
are later consumers of this same core, not parallel completion targets. Agents
are Python/LangGraph; the orchestrator is Go. A catalog count or code size is
not evidence of SREGym-equivalent capability.

## One check entry point

When a laptop/runtime is available, use a Python environment with the pinned
`test/agent-llm/agent/requirements.txt` already installed. This is retained for
later, not a request to run it now.

```
KORIX_NATIVE_PYTHON=/absolute/path/to/python bash scripts/mode1-check.sh --local
# Optional real runtime validation, requires a working Docker daemon:
KORIX_NATIVE_PYTHON=/absolute/path/to/python bash scripts/mode1-check.sh --docker
```

The local route runs formatting/vet/race/build, actual Python graph unit tests,
both actual native-Python CLI/fake-provider/backend flows, Docker-gate compile
and seed/process/dependency admission. It never silently skips missing Python.
Docker route additionally builds synthetic fixtures and runs five native CLI
gates, including fresh two-repeat graph/seed/process/dependency deployments.
No `.env` or external model key is read. Docker may download public images and
Python packages. It touches only generated labeled test resources, although
image cache/build disk is used. CLI evidence stays in logged korix-results paths.
Do not delete unrelated containers or weaken isolation to make a test pass.

## Coverage and missing evidence

| Capability | Implemented and automated | Remaining |
| --- | --- | --- |
| Whole lifecycle | Shared admission/setup/baseline/confirmed fault/symptom/agent/hidden grade/cleanup | New data/dependency paths lack real Docker success here; crash/host death recovery incomplete |
| Apps | Explicit image/Dockerfile and controlled graph subset, HTTP readiness, resource policies | General own-app import; wider protocols/app catalog; Kubernetes runtime |
| Data | Declarative SQLite fresh volume, hash and cell readback, strict JSON/identity-record checks | PostgreSQL/MySQL, backups/journal/replica checks, transaction workloads, independent direct storage oracles |
| Incidents | Versioned inspired config pattern; authored primary/dependency crash archetypes | Broad source-grounded catalog; network/resource/storage/source failures; app-specific faults |
| Investigation/repair | Native Python get/set env, HTTP, primary restart, scoped graph status/restart | Source/config edits/rebuild, logs/metrics/traces, richer dependency config, reversible action journal |
| Verification | Hidden functional/data checks, expected symptom, preservation and bounded workloads | Independent diagnosis scoring, topology/resource invariants, forbidden-fix rules, real transaction evidence |
| Reproducibility/history | Durable results/phase/actions/usage/cleanup, independent graph runs | Fully pinned source/image/agent/data identities, complete reopenable private trajectory and crash recovery |

SREGym source guide: [reference mechanisms and gaps](core-reference-map.md).
Inspected 53c03e and fetched newer e382324; consulted data-owning files are
unchanged, conductor adds pod networking. Our container crash is not a kubelet
failure; HTTP record projections are not its recovery/transaction oracles.
Do not report complete mode1 or upstream parity from these narrower tests.
