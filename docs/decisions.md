# Decisions

## Docker access: `docker` CLI behind a small seam (provisional)

`internal/dockercli` builds `docker` argument lists and parses its output; a
caller supplies the function that runs `docker`. Reasons:

- No new dependency. Testcontainers for Go v0.44.0 needs a long list of modules
  (moby client, containerd, otel, gopsutil and more; see its go.mod).
- Argument lists are visible and unit-testable without a daemon.
- Every resource gets a `korix.run=<unique id>` label, and cleanup filters on
  it. Cleanup refuses an invalid or short run id so a bad value can never widen
  the filter.

What this gives up, compared with Testcontainers: its Ryuk reaper removes
labeled resources even if the test process dies
(https://golang.testcontainers.org/features/garbage_collector/). Korix has
no reaper yet, so a crashed run leaves labeled resources until someone cleans
them. Revisit once a real backend run shows how often that matters: options are
a Ryuk-style helper container or a `korix clean --run <id>` command.

SREGym's container runner also shells out to `docker`. That is a design
reference only. It is not evidence the approach is reliable or secure.

Nothing in this decision has been exercised against a real Docker daemon.

## Two real-Docker checks, deliberately separate

- `make docker-smoke`: shell script, no Korix code. Only says whether the
  host's Docker can build, run, kill and clean up labeled resources. It records
  the busybox:1.36 digest it actually used (the tag is mutable).
- `make docker-live`: Go test (build tag `dockerlive`) that drives
  `internal/dockerbackend` against real Docker with the same fixture. It checks
  the backend, not a full run: there is no agent or scenario file in the loop,
  and `korix run` is not implemented.

Neither has been executed yet. Ryuk-style crash reaping is not a guarantee
against every crash (Ryuk can also be killed); the label scheme only makes
leftovers findable and removable by run id.

## Infrastructure errors are not app results

A command check whose exec transport fails (docker unreachable, cancelled
context, docker's own exit 125) yields reason `infra_error`. The verdict lists
it under `infra_errors`, and the runner ends the run as an unscored
environment failure (`check_infrastructure_error`) at baseline, manifest or
grade. Only a command's own non-zero exit counts as a check failure.

The Docker backend refuses scenario settings it does not implement
(`app.data`, compose, fault types other than process_kill) instead of
ignoring them. The 256m container memory cap is a Korix default
(`Backend.MemoryMB`), not a scenario field.

The smoke script prints cleanup errors, verifies leftovers on every exit path
(an unlistable daemon counts as "unknown", which fails) and never lets cleanup
change a non-zero exit code to zero. This is tested against a fake docker
only; it is not a guarantee about real Docker.

## process_kill: host-side signal, crash by default

Found by a real-Docker run, not by tests: the first recipe ran
`docker exec <c> kill 1`. A signal sent from inside a PID namespace only
reaches PID 1 if PID 1 installed a handler (pid_namespaces(7)); BusyBox httpd
had none, so the "fault" did nothing. The fixture was patched with a trap
entrypoint (commit 76d651e, kept), but the recipe was still wrong for real
apps and needed `kill` inside the image.

Now signals are sent from the host. `crash` (default) is `docker kill
--signal KILL`. `graceful` is `docker stop --time <grace>`, which uses the
image's own stop signal rather than forcing SIGTERM. I first made `mode`
required; the user then delegated the choice, and the survey (Docker kill,
Pumba, Chaos Mesh, Litmus, Gremlin, SREGym's grace_period_seconds=0) all point
to a hard kill as the default, so required was friction. Loosening
required to optional keeps every earlier scenario valid.

Confirmed only against a fake docker. `make docker-live` exercises crash.

## Classifying `docker exec` failures (correction)

An earlier note here treated docker's exit 125 as the "docker itself failed"
signal for `docker exec`. Docker's documented 125/126/127 belong to
`docker run` (https://docs.docker.com/engine/containers/run/, "Exit status");
the exec reference (https://docs.docker.com/reference/cli/docker/container/exec/)
only says exec works while PID 1 runs and documents no exit code for its own
errors. So the backend now decides like this:

1. docker did not run to completion (binary missing, context cancelled), or exit 125: infrastructure error.
2. stderr shows the daemon refused ("Error response from daemon", "Cannot connect to the Docker daemon"): inspect the container. Stopped means the app is dead, so the check fails as an app result. Running, or inspect itself fails, means infrastructure error.
3. Anything else: the command's own exit code.

Rule 2 depends on docker's error text, which is a heuristic. The dockerlive
test logs what a real daemon returns for exec into a stopped container and
asserts the classification; until someone runs it, this is unverified.

## config_failure and reset (env source implemented, unrun on real Docker)

SREGym's config faults (inject_virtual.py, e.g. env variable shadowing) edit a
Kubernetes Deployment, save the original, and re-apply it in `recover_fault`;
the conductor records cleanup errors as a result instead of crashing. Korix
keeps the snapshot, mutate, restore shape and the recorded cleanup failure, and
does not copy kubectl, configmaps or probes.

- Applied is proof of the requested change, not "running". Manifestation and
  infrastructure errors are separate outcomes.
- A base-spec restore resets configuration only. No isolation claim.
- `source` defaults to `file` when `file` is given, so the existing benchmark
  example keeps its meaning. `required` params changed: `file` is now required
  only for source `file`.
- Env source: the app container is removed and recreated from the base spec;
  the address is re-read and a stopped app gets an unreachable address so
  checks fail as an app result. Revision coverage: the user's live run covered b1a9484 (process_kill
  and exec classification); later commits are unit tested only.

## App root filesystem is writable by default (correction after a real failure)

The user's first real `korix run examples/resilience.yaml` ended `NOT SCORED:
environment/setup_failed` with `docker port ...: No public port '80/tcp'
published`. Cause, from the official nginx image docs
(https://hub.docker.com/_/nginx, "Running nginx in read-only mode"): nginx needs
write access to `/var/cache/nginx` and `/var/run`. Korix started every app with
`--read-only` and no writable paths, so nginx exited at start, and an exited
container has no published port. The earlier fixtures (busybox httpd) did not
need writes, which is why nothing caught it. The docs are the evidence; the
container's own logs from that run were not captured, so this cause is
grounded but not observed.

Changes: `--read-only` is now opt-in (`Backend.ReadOnly`, off by default); the
app keeps a writable layer, with the memory cap, loopback-only publish, no host
mounts and no extra capabilities unchanged. A failed port lookup on a stopped
container now reports the exit code and the last log lines instead of the bare
docker error. Still an environment failure at setup (the app never ran), not an
app finding. New live test `TestLiveBackendStartsOfficialNginx` covers the
shipped example's image; it has not run yet.
