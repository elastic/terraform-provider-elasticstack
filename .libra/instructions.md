# Libra review guidance

Follow `AGENTS.md` and the conventions in `dev-docs/high-level/coding-standards.md`.

- Do not raise issues CI already covers: syntax, build, lint, or test failures. Read check results instead of re-deriving them.
- Functional requirements live in `openspec/specs/` and in active changes under `openspec/changes/`. Flag implementation that contradicts a documented requirement.
- Generated code (`kbapi` clients, `docs/`) is regenerated, not hand-edited. Flag manual edits to generated output.
- Require focused regression or acceptance coverage for behavior changes to resources and data sources.
- Flag unrelated changes and opportunistic cleanup outside the PR's stated scope.
