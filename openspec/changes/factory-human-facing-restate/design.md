## Decisions

- **Shared include.** The restate text lives once in `.github/workflows/shared/factory-restate.md`, imported by `research-factory` and `change-factory`. If the import cannot carry prompt text, duplicate it in both prompts.
- **Nested disclosure.** The restate comes first; the remaining research content sits inside one outer `<details>`. Marker detection, `locateMetadata` and `extract-research-comment` scan the full text for the marker and the inner metadata block, so nesting does not affect them. The nested-wrapper fixture task proves it.
- **No readiness claim.** The restate does not assert readiness; the quality gate and labels stay authoritative.
- **Scope.** No CI enforcement, no wait or approval step, no risk gating. Review-agent coverage lands with #5645.
