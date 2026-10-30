# Reopenable private run history

Each native agent run now retains `trajectory-private.jsonl`, mode0600, outside
app/agent build contexts. Controller records allowed tool requests and
responses after its evidence-retention filter with sequence/time and started/ended stages. It writes+fsyncs the
start BEFORE an effect and the end BEFORE the reply. A persistence failure
prevents further effects/replies from being treated as successful; the agent
phase becomes unscored. The file is bounded to16MiB. It records permitted model
history/replies and tool observations. Provider HTTP headers, the gateway bearer
token and broker process/key environment are never fields in this trace schema.
This is a data-flow boundary, not a claim that arbitrary model/app text is safe.
`agent-context-private.json` separately retains the authored task, tool list,
permitted services and visible-env NAMES, not hidden grading or environment data.

Environment tool values are withheld, including innocuous values. Native
set_env arguments and get_env results are also withheld when they reappear in
structured model messages. Other JSON credential-named fields, obvious bearer/
basic strings, credential URLs and key=value forms get best-effort filtering.
The controller task and stderr copies use the same text filter. No secret values
are loaded or collected to build this filter. Stderr is private mode0600.

These files still contain private app/model content. Filtering is NOT universal
credential stripping: arbitrary unlabeled free text, fragmented/encoded secrets,
unknown field names and copied environment values outside recognized tool shapes
can remain. They are NOT safe to share, NOT browser API output and NOT agent-writable mounts. Only use
synthetic/approved app data with external models. Gateway value-free audit and
browser summaries remain separate. Denied request bodies are not put in the
private trajectory. No raw history is added to result.json or the browser.

```
korix inspect-run --out korix-results/RUN
korix inspect-run --out korix-results/RUN --private-trajectory
```

The default reopens recorded result/provenance/data/usage/plan/phase/action
evidence and reports private trajectory row count, not its contents. The flag
explicitly includes retention-filtered private trajectory and agent context in local output.
It starts no Docker, agent or model calls. Missing result/cleanup evidence stays
missing; a phase start without end is not a pass. Inputs must be a real output
directory and bounded regular evidence files; artifact symlinks are refused.
Partial/corrupt JSONL is reported as unreadable, never repaired into success.

This records the tool boundary, not hidden model reasoning, provider-internal
activity, complete app logs or all Docker operations. Evidence integrity is
local durability, not a cryptographic tamper-proof journal. Host death can
leave an unmatched start and unknown cleanup. Full browser-safe trajectory,
complete run discovery/export and safe recovery of abandoned runtimes remain
work. Existing API run history still exposes only allowlisted projections.

Owning SREGym source inspected: `sregym/run_artifacts.py` keeps controller-owned
runtime artifacts separate from agent content and finalizes after stop/reap;
Stratus driver trajectory serialization retains tool-call IDs for correlation.
Korix implements its own controller-owned sequence boundary and private local
reopen path, NOT their opaque-publication/ATIF conversion or full trajectory
format. Native provider call IDs remain inside recorded native messages.

Automated tests prove failed start recording prevents mutation, failed end
recording prevents successful reply, private permissions, default withholding,
explicit reopen, failed/incomplete run handling and symlink refusal. Both actual
Python/native CLI flows produce and reopen these files with fake provider and
backend. Credential fixture tests cover authorization/cookie/API-key JSON, nested native
arguments, environment result correlation, credential URLs, ordinary preserved
app data, residual unlabeled text and nesting limits. Execution inputs are not
changed by persistence filtering. New real-Docker history evidence remains
unverified here.

New runs additionally persist `runtime-owner.json` and hold a local output lock.
[Explicit abandoned-run reconciliation](abandoned-run-recovery.md) reopens that
ownership, requires a fresh reviewed inventory digest, and retains separate
private `runtime-recovery.jsonl` evidence. It never synthesizes missing phase
endings or rewrites the original result/API cleanup status. Data is retained
unless explicitly selected for deletion. Actual killed-process lock/reopen tests
use simulated Docker, not new live-runtime success.

## Correlated value-free action timeline

New gateway action rows include a monotonic call sequence. The started row is
persisted before dispatch, and the ended row keeps the same sequence. This also
covers calls refused by policy, without retaining denied arguments. Private
trace sequences use that same call sequence, but private trace bodies remain
outside browser history. Sequence allocation plus start persistence is serialized;
concurrent requests cannot reorder the recorded starts.

After a run stops, authenticated `GET /v1/runs/{id}/actions` reopens only the
bounded regular `tool-actions.jsonl`, not the private trajectory. It returns
allowlisted tool names, sequence, start/end time, HTTP status, output byte count
and explicit completed/uncertain counts. A completed call means the controller
recorded a response boundary. It is not proof a mutation succeeded, the agent
received the reply, or independent grading passed. A 502 may follow a partial
effect. An unmatched start remains uncertain, with no retry or resume.

Active runs receive 409 rather than a potentially half-written timeline.
Missing journals are explicitly unavailable, not zero actions. Legacy rows
without sequences remain uncorrelated: no guessed start/end pairing or
completeness is reported. Invalid ordering, orphan/duplicate completions,
mismatched tools, bad times/status/counts, truncated JSON and symlinks fail.
The journal is bounded to 4MiB/10000 rows. Arguments, output text, target names,
raw errors and model contents are omitted by construction, not by trying to
scrub private strings. Unknown tool names become `unknown`.

Terminal JSON history exports include the same timeline and uncertainty. Active
exports remain point-in-time summaries without it. A corrupt action journal
prevents a terminal export instead of silently claiming complete evidence.
Existing pre-sequence history still reopens with an explicit legacy limitation.
Actual killed-writer and service-reopen tests preserve an unmatched started
mutation as uncertain and interrupted cleanup as unknown. Joined actual local
PostgreSQL/app/Python authenticated pass/fail/cancel/reopen tests exercise the
route and export. Docker/model choices remain simulated; this is not complete
raw history, tamper-proof evidence or action recovery.
