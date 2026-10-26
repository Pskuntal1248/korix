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
