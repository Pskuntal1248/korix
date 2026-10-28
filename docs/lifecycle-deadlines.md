# Controller deadlines and cancellation

The runner checks context before invoking each phase callback and after a
callback returns. Returning nil after cancellation or a phase timeout cannot
advance to grading or become success. An agent's own time limit is a scored
`agent_timeout`; cancellation or deadline on the parent run is an unscored
`run_cancelled` or `run_deadline_exceeded`, even if an adapter reports an
application/agent error at the same time. The original durable phase evidence
remains available. Teardown still uses its own bounded background context and
runs once; cleanup failure cannot replace the earlier failure.

Observation's own completed timer is normal, but a parent's cancelled/expired
context is not. Resilience mode's no-symptom manifest window explicitly signals
its normal completed observation. Other callback failures retain their original
reason/evidence instead of being replaced by a generic deadline. Observation
errors are no longer discarded.

These are checks at lifecycle boundaries, not forced termination. A backend or
agent adapter must still honor context during its work. A hung goroutine, host
or process death cannot be forcibly repaired by these checks. There is no
continuous cancellation guarantee between every instruction and no automated
external-resource recovery claim. Tests exercise real contexts, callback late
success, cancellation before callback, agent timeout, parent deadline,
observation timer distinction, skipped grading and bounded teardown with fake
backends and actual local HTTP. New real-Docker behavior remains unverified.
