# Agent Memory

This folder is the portable project handoff state.

## Resume Protocol

1. Read `README.md`, `STATE.json`, `PROGRESS.md`, `CONTEXT.md`, `DECISIONS.md`, `TOOLKIT.md`, `FINDINGS.md`, and `RULES.md`.
2. Verify the branch and working tree against `STATE.json`.
3. Reconcile repository state and test results over memory.
4. Continue at `STATE.json.position.next_task_id`.
