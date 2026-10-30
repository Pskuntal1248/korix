# Local validation and acceptance boundary

2026-10-30, combined source-led Docker adaptation.

- Full Go race suite PASS after restoring the existing reference native packager.
- go vet ./... and binary build PASS.
- Python222 tests PASS with1 optional reviewed Gemini-package fixture skipped.
- Pinned actual Claude2.1.314 configured Go broker/privatepipe/supervisor/native
  gateway test PASS under race in isolated kernel network: submit, simulated
  env repair, unknown generation receipt STOP, insufficient before forwarding.
- Actual pinned Stratus graph/driver tests PASS: diagnosis/mitigation, none/naive/
  validate retries, summary/reflection, stage transitions, preflight, source/env/
  graph/mixed LIFO undo and rebuild, public observations, exact AlertOracle.
- Bundled source/wheels package tests PASS. No vendor Claude binary included.
- Preserving updater conflict-abort before writes, clean apply and idempotence PASS.
- Docker-smoke script logic PASS with fake Docker. Not real Docker evidence.

Not performed here: real Docker container execution, real provider inference,
current account/model access or live rate verification. User-host Docker and
OpenRouter acceptance are the operator's next step, not claimed completed.
No model requests, paid probes, new subscriptions or credentials were used.
Native provider receipts in tests are synthetic. Client estimated cost is not a
billing receipt. Source platform boundaries are in docs/stratus-source-map.md.

Earlier delivered archive remains unchanged at SHA256:
f8686896bc6285f0de22c6cf8aac87c8724cad1011c3258fb8b364815e85f2b9.
This source tree includes that baseline plus continuation changes; updater refuses
unknown local edits rather than overwrite them. Do not copy the full tree over an
edited checkout wholesale. No generated approval or key is supplied by this work.
