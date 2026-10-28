# Supported own-app onboarding (experimental)

`korix onboard --project DIR --runtime-policy FILE profile.yaml` compiles
explicit owned-app inputs, checks the controlled Compose subset and runs the
same effect-free admission as `admit` and `run`. No Docker/model calls, secret
reads, package installs or repository scripts occur. It never substitutes a
bundled fixture for an unsupported application.

The profile declares `apiVersion: korix/onboarding-v1alpha1`, `name`, `compose`
and `primary`. Primary HTTP port/readiness are taken from the declared Compose
service, not guessed from a language manifest. It also requires the existing
`agent` configuration, explicitly pinned `incident`, app-specific hidden
`checks`, at least one unrelated `preserve` check and phase `limits`. Optional
`config`, `data` (including explicit SQLite retained archive recovery) and `restart` use the existing shared contracts. Unknown fields,
aliases, multiple documents, unsupported Compose and missing/incompatible inputs
fail before execution. There is no default model, provider, key, price or spend
approval. Existing policies and tool/service/key grants remain required.

Default output is a small value-free readiness summary, not app checks, task,
records or configuration. `--scenario` emits the private admitted Scenario YAML
to stdout for the operator to save in a protected file and use with existing
`admit`/`run` commands. It does not write files or start a run. Generated YAML can
contain private authored data/checks/config; do not publish it or put credentials
in any profile. A successful result says runnable for this installed adapter,
not tested, compatible at baseline, or authorized to spend.

This removes manual assembly of internal scenario mode/app-port/fault wiring,
not the need for the owner to specify real business behavior and safe checks.
It is a bounded explicit configuration compiler, NOT automatic code-only import,
Kubernetes, general existing-Compose support, learned business correctness or a
completed mode1 product. Metadata discovery remains separate and runnable=false.

Tests use an independent temporary owned-app declaration (web/worker images and
owner-selected business/preservation checks), plus byte-identical round trips of
the existing JSON config/accepted-data/restart incident. CLI summary/private-YAML
and subsequent admission are tested without Docker or a provider. The joined JSON-incident actual-process native test now first invokes this CLI
compiler, parses its private scenario, then executes app writes, native repair,
independent verification and restart. Its container lifecycle/images/provider
remain simulated. This is still an explicit synthetic profile, not arbitrary
app onboarding or new actual Docker/model success.

Sources: the source-inspected SREGym Application metadata/deploy/workload split
is discussed in [reference map](core-reference-map.md). This implementation uses
Korix's [application runtime](application-runtime.md) and [admission](admission.md)
contracts rather than executing imported Compose or upstream deployment code.
