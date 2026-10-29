# Controlled Flaskr API model test (prepared, not live-validated)

This opt-in gate is not part of `make check` or `dockerlive`. It builds the
reviewed local app and agent Dockerfiles and can spend real money. A config is
an operator's execution control, not evidence of the owner's consent. Obtain
approval for the selected model/provider, disclosures, total and one attempt
before preparing a grant or invoking the paid gate. No current shipped approval
or successful real-model result is implied by this document.

## App and independent truth

`test/flaskr-model/app/flaskr` is the official Flask tutorial from release3.1.2,
commit `2c1b30d0503cfb064f1cb252e6614a06915a362a`:
https://github.com/pallets/flask/commit/2c1b30d0503cfb064f1cb252e6614a06915a362a
The upstream license is retained. `start.py` and the Dockerfile are local test
wrappers. No upstream repository is modified. Two synthetic posts have distinct
fixed timestamps. Only `flaskr/blog.py` is agent-readable/editable. A separately
pinned fixture changes exactly `ORDER BY created DESC` to `ASC`. Controller-owned
checks verify title order, post body text, exact SQLite rows, hello and login.
Checks and fixture are not app build inputs or model context. The agent receives
a symptom and its editable path, not the fault patch or expected output.

SQLite is deliberately reseeded on every container start/rebuild. Exact row
checks prove current synthetic contents, NOT persistence, accepted-write
retention, database recovery or migration safety. Runtime isolation is checked
using the existing controller invariant projection. This is a functional repair
gate on a trusted local build, not a hostile-build security claim.

The unpaid local app check uses an environment with Flask3.1.2 installed:
`python scripts/verify-flaskr-local.py`. It launches real local HTTP processes
and expects baseline PASS, injected FAIL and restored PASS. It is not Docker,
model or API evidence. `make check` validates admission and policy separately.

## Operator grant and key

The browser still cannot supply a model, credential, price or budget. A project
entry in the private server JSON may contain `model_approval` with these fields:

- `id`: unique simple lowercase identity, never reused for a retry.
- `project_id`: exact configured project ID.
- `profile_sha256`: canonical parsed non-model profile digest. Obtain it with
  `korix onboard --project test/flaskr-model --profile-digest test/flaskr-model/the emitted repo-derived experiment profile (previously the hand-authored profile.yaml; the emit path reproduces the reviewed fixture exactly and contract tests pin that equivalence)`.
  This command performs static admission, not model or credential access.
- `expires_at`: future RFC3339 UTC time, at most24hours away at validation.
- `env_file`: explicit local literal-key file outside every configured project
  tree/build context. Relative config paths resolve from the config directory.
- `model`, `provider`: reviewed fixed OpenRouter model and single provider slug.
- `max_calls`:1..10; `max_tokens`:1..4096; positive current
  `input_usd_per_million`, `output_usd_per_million`; `max_run_usd`: positive,
  at most0.05. These are hard bounds for this first-run slice, not price promises.

The project entry is `{id, name, project, model_approval}`. First-run model grants cannot be combined with graph experiments in the same server config. Config can remain
outside the repository; it contains a key-file path, never a key value. Keep
config/history private. No key creation or cap change is automated. Never put
keys in the profile, source, chat or screenshots.

The provider key must already have a dedicated **lifetime, non-resetting**
remaining allowance greater than0 and no larger than this run's approved cap.
An existing key with the full$5 available or unlimited allowance is refused.
This requirement must be explained before running, not discovered by spending.
Read-only GET `https://openrouter.ai/api/v1/key` checks the allowance; no account
or key mutation occurs. Exported `OPENROUTER_API_KEY` takes precedence over the
explicit file, so remove a stale exported key before using a dedicated file.
The exact preflighted key is retained in host memory for the broker, never
reread from a changed file, serialized or given to the agent container.

The application cap is not a billing guarantee. Provider enforcement and accurate
reported pricing remain dependencies. Routing pins one provider, disables
fallbacks and denies data collection. A route that cannot honor these constraints
fails; it is not replaced by another route. The key must not be shared with
other active runs. Concurrent external use or later owner cap changes are outside
this preflight's control. Source and model-visible tool results are disclosed to
the chosen provider under the approved scope.

Registration and digest calculation do not read the credential or call a
provider. Start durably consumes `.model-attempts/<approval-id>.json` before
preflight/engine effects. Failure, cancellation, missing credential, timeout or
unknown result never restores the allowance. Do not delete claims/history to
retry. A new attempt needs a new approval and identity. Reusing the same ID with
changed settings does not reset it. Expiry/profile mismatch or browser overrides
fail closed. Capabilities indicate operator configuration, not owner authority,
a still-unused grant or provider availability.

## Joined gate contract

After the selected model/cost/design and code batch are reviewed, the gated test
is `TestLiveFlaskrRealModelAPI` under build tag `realmodel`. It requires
`KORIX_REAL_MODEL_APPROVED=yes`, `KORIX_REAL_MODEL_CONFIG` pointing to reviewed
operator JSON, and an absolute `KORIX_REAL_MODEL_HISTORY` durable directory.
The flag is a local opt-in, not a substitute for consent. No ready-to-run paid
config is shipped here.

It uses the actual authenticated HTTP handler and shared engine, not a CLI
execution shortcut: discover -> register -> start -> baseline -> injected source
fault -> external model/native tools -> independent grading -> cleanup -> close
and reopen durable history -> result/export. HTTP requests are in-process;
this does not test browser UI, socket/auth deployment, or frontend integration.
It also independently asks Docker for run-labeled containers/networks/volumes
and requires none remain. It preserves the original app source, logs the durable
run ID, and writes a safe summary export after all assertions pass. Failure
history remains in place even if the final safe-export assertion is not reached.
Do not repeat the test after a failure without investigating the recorded run.
No automatic retry is built in.

Current evidence: static admission, model-approval/key-limit unit and race tests,
local actual Flask HTTP oracle, and gate compilation. Docker dependency install,
external model compatibility/repair, provider privacy-route availability, real
billing and the joined paid gate are still unverified. Safe export omits raw
source, prompts, tool output and hidden checks; private local trajectory remains
separate. This does not claim complete raw-history export.
