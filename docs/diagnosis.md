# Independent authored-label diagnosis

A repair pass says that configured behavior recovered. It does not say the
agent identified the cause. Optional `diagnosis: {component, cause}` holds a
hidden authored expectation, separately from the incident binding and repair
checks. The component must name a declared graph service. Labels are bounded
lowercase identifiers, not free text, commands or a semantic model judge.

`submit_diagnosis(component, cause)` is a native Python/LangGraph tool through
the broker and gateway. One submission is recorded per deployment. It does
not end repair, reveal correctness or grant a mutation. `submit()` still ends
the agent phase. Repeated diagnoses and calls after repair submit are refused.
The task should explain the allowed vocabulary without revealing which label
is correct; the synthetic template lists four possible cause labels.

After the agent phase, the controller compares the recorded labels with the
hidden expectation. Result `diagnosis` contains verified/submitted/passed,
a stable reason and the limited scoring scope, not the hidden expected labels.
Functional/data/config/restart verification runs independently. When that
repair sequence completes, `repair_passed` distinguishes its result from the
combined result. A correct repair with wrong or absent diagnosis is a scored
agent failure (`diagnosis_incorrect` or `diagnosis_missing`), with the passing
repair verdict/restart evidence retained. A correct diagnosis cannot excuse
broken behavior, data loss or missing runtime evidence. Infrastructure failure
remains unscored, not an incorrect diagnosis.

The expectation stays out of agent context, native schemas and public admission
output. The submitted labels remain private tool-boundary evidence. No LLM
judge, root-cause narrative analysis, evidence citation rubric or continuous
knowledge checkpoint is implemented. Exact authored labels can be guessed;
passing this rubric is not proof of general diagnostic skill.

`test/multiservice/diagnosis-scenario.yaml` joins diagnosis to the incident-library
JSON config path, accepted app writes and dependency restart. Actual local
HTTP/TCP/SQLite/Python graph tests include correct/wrong/missing diagnosis,
repaired operation with incorrect diagnosis, bad repair with correct diagnosis,
false acknowledgment and backing-data/config violations. Docker lifecycle,
volume/image replies and the provider are fake. The optional real-Docker
Diagnosis CLI gate is compiled only, not executed here.

Source consulted: SREGym `conductor/oracles/diagnosis_oracle.py` at
53c03e673fbddc97cd285755f9b37957f9ae6d94 distinguishes diagnosis answers from
mitigation and records a checkpoint. Korix implements its own exact-label
contract, not that environment checkpoint or SREGym's semantic/LLM judge.

Browser history now includes allowlisted diagnosis/repair verdict booleans and
stable diagnosis reasons, plus bounded accepted-work/direct-data/runtime/
restart summaries. It excludes expected/submitted labels, records, fixture
hashes, receipt events, service names, raw invariant scope and nested before
checks. This is a status projection, not full browser-safe trajectory export.
Once independent grading begins, repair_passed is false until all repair and
restart constraints pass, even if an early data/config failure ends grading.
