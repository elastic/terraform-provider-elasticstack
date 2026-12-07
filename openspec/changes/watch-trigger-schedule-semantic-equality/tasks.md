## 1. Trigger semantic equality

- [x] 1.1 Add `canonicalizeWatchTrigger` in `internal/elasticsearch/watcher/watch/trigger_schedule.go`
      (arrays, cron keys, month-day numbers, sorted sets; input never mutated).
- [x] 1.2 Switch `trigger` in `schema.go` and `models.go` to `watchTriggerType()` / `watchTriggerValue()`.
- [x] 1.3 Extend the `trigger` attribute description.

## 2. Tests

- [x] 2.1 Unit tests for the canonicalization and for `StringSemanticEquals` (equal shorthand, real
      changes still differ).
- [x] 2.2 Acceptance test `TestResourceWatch_triggerScheduleShorthand`: create with `daily.at` string,
      update to a single `weekly` object with a day name, then `at = ["noon", "12:00"]` (Elasticsearch
      stores one of them); each step fails without the matching fix with the inconsistent result error.

## 3. Validate

- [x] 3.1 `go test ./internal/elasticsearch/watcher/...`
- [x] 3.2 Watch acceptance tests against a local stack (9.5.5).
- [x] 3.3 `make docs-generate`, `make check-openspec`.
