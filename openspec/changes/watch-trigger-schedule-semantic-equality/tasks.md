## 1. Trigger semantic equality

- [x] 1.1 Add `canonicalizeWatchTrigger` in `internal/elasticsearch/watcher/watch/trigger_schedule.go`
      (arrays, cron keys, month-day numbers, sorted sets; `daily.at` keeps order; input never mutated).
- [x] 1.2 Switch `trigger` in `schema.go` and `models.go` to `watchTriggerType()` / `watchTriggerValue()`.
- [x] 1.3 Fill Elasticsearch's defaults for absent or empty schedule fields before canonicalizing; an empty
      `weekly`, `monthly` or `yearly` array becomes one default entry.
- [x] 1.4 Parse whole-number strings only; one `nameTable` each for week days and months.

## 2. Tests

- [x] 2.1 Unit tests for the canonicalization and for `StringSemanticEquals` (equal shorthand, defaults,
      daily order kept, non-integer strings, real changes still differ).
- [x] 2.2 Acceptance test `TestResourceWatch_triggerScheduleShorthand`: daily, weekly (single object, day
      name, `at = ["noon", "12:00"]`), hourly, monthly and yearly shorthand; changed time, changed day and
      reordered daily times are planned as updates.
- [x] 2.3 Acceptance test `TestResourceWatch_triggerScheduleDefaults`: `daily = {}`, `daily.at = []`,
      `hourly = {}`, weekly with only `on` or only `at`, monthly with only `on`, `yearly = {}`, and empty
      `weekly`, `monthly` and `yearly` arrays.

## 3. Validate

- [x] 3.1 `go test ./internal/elasticsearch/watcher/...`
- [x] 3.2 Watch acceptance tests against a stack (upstream CI matrix, 8.0.1 to 9.6.0-SNAPSHOT).
- [x] 3.3 `make docs-generate`, `make check-openspec`.
