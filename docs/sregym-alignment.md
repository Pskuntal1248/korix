# SREGym alignment (reference, not a port)

User steering: "do things like SRE gym". This records what was consulted in
the actual SREGym source and what Korix takes from it, with explicit
differences. Korix keeps its own runner/scenario contracts; no parallel
framework is added.

Consulted 2026-10-29 against the live `main` branch (exact commit pin
unavailable at fetch time - the GitHub API was rate-limited; URLs below are
the exact pages read):
- README, https://github.com/SREGym/SREGym: problems run up to two agent
  stages, diagnosis then mitigation. Deployment is kind/Kubernetes;
  Docker-in-Docker is experimental. The curated SREGym-Lite set is described
  as running "easily on a Kind setup with 8 vCPU and 16 GB of memory" - a
  Lite-on-kind statement, not a general hardware minimum.
- Oracle base class,
  https://raw.githubusercontent.com/SREGym/SREGym/main/sregym/conductor/oracles/base.py:
  `capture_baseline()` is a per-oracle hook called after deploy and before
  fault injection, and defaults to a no-op - so SREGym makes baseline
  capture POSSIBLE at the right point in the lifecycle; it does not prove
  every problem enforces a healthy functional baseline. Oracles return
  structured verdicts {success, reason, failure_class, detail} with stable
  snake_case reason codes kept separate from human log output; long-running
  oracles may declare evaluation_timeout_seconds.
- Oracle directory,
  https://github.com/SREGym/SREGym/tree/main/sregym/conductor/oracles:
  one file per problem's oracle (detection, diagnosis, mitigation,
  sustained_readiness, workload, plus per-fault mitigation oracles).
- Service layer,
  https://github.com/SREGym/SREGym/tree/main/sregym/service: apps deploy via
  Helm charts on Kubernetes (helm.py, kubectl.py, k8s_proxy.py); khaos.py /
  khaos.yaml drive fault injection; per-app dirs under service/apps.
- Generators,
  https://github.com/SREGym/SREGym/tree/main/sregym/generators: separate
  fault/, workload/ and noise/ generator packages.

What Korix already has that matches, with the Korix difference:
1. Baseline-before-fault ordering. Korix's joined path
   (docs/repo-onboarding-path.md) runs live validation and baseline health
   BEFORE any incident and keeps build success, healthy baseline and
   resource fit as separate claims. This matches the lifecycle point SREGym
   exposes through capture_baseline; Korix makes the healthy baseline
   mandatory for an admitted incident, which SREGym leaves to each oracle.
2. Independent named oracles. SREGym's per-problem oracle files with stable
   reason codes map to Korix's named independent checks with an explicit
   expectedCheck binding and preserve checks. Korix check results already carry stable machine-readable reason codes;
   the runner separately attributes infrastructure, application and agent
   failures. A sustained infrastructure-unknown sample stops evaluation and
   cannot be erased by later success. No new framework is needed;
   scenario.Check already carries id/type.
3. Workload. SREGym has generators/workload; Korix has scenario.Workload
   and internal/workload. Same idea, Korix stays HTTP-level against the
   admitted app.
4. Fault binding. SREGym binds one fault generator per problem; Korix binds
   incident key/value to a target with the 8 executable fault types, and
   repoinfer proposes compatible faults from discovered app traits.
5. Resources. SREGym documents a fixed kind envelope for the Lite set.
   Korix instead measures per-app profiles and admits under an explicit
   operator policy (internal/capacity), because Korix runs on the user's
   own machines with unknown co-tenancy, not a dedicated cluster.

Explicit non-goals (do not copy blindly): no Kubernetes/kind requirement, no
Helm charts, no curated app catalog - Korix onboards the user's own repo
through repoinfer, which SREGym does not do. No LLM-as-judge oracles; Korix
checks stay deterministic and controller-owned.
