# Local testing UI

The testing UI is embedded in `korix serve`; no frontend install is needed.
Start the server with the same reviewed operator configuration, private history
and token-file flags you already use, then open the printed loopback address in
that machine's browser. Use that exact host and port. Paste the **local API
bearer token from the private token file**, not your OpenRouter key. Never post
that token into chat. It is held only in this browser tab's memory and is cleared
on disconnect or page reload.

The UI lists registered experiments and history, starts one selected experiment
with a fresh idempotency key after confirmation, requests cancellation, follows
phase events, shows redacted results and terminal action metadata, and downloads
redacted history. It does not silently retry a start or reconnect a failed event
stream. After an ambiguous start, refresh history before doing anything else.
Cancellation is a request, not proof that cleanup finished.

Model keys, private prompts, full tool output and raw operator logs are not
exposed. Benchmark mode and browser-side model/budget configuration are not
implemented. Paid runs still require a reviewed server-side approval and its
persistent aggregate allowance. A visible experiment is not proof of remaining
allowance. This UI cannot renew or reset a consumed approval. Existing histories
must be opened with their original server configuration and history directory;
this UI does not scan the host for old runs.

Host, Origin and bearer checks remain in place for the API. Static shell assets
contain no account data and require no bearer token, but still require the exact
configured Host and allowed Origin. With no separate `--origin` configured, the
same loopback HTTP origin is allowed so browser POST requests work. An explicit
`--origin` retains its existing meaning; use the same local origin for this UI.
