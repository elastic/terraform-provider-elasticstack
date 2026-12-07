## Why

A watch whose `trigger` uses the schedule shorthand fails apply with "Provider produced inconsistent result
after apply", for example:

```hcl
trigger = jsonencode({ schedule = { daily = { at = "00:30" } } })
```

```text
produced an unexpected new value: .trigger: was
cty.StringVal("{\"schedule\":{\"daily\":{\"at\":\"00:30\"}}}"), but now
cty.StringVal("{\"schedule\":{\"daily\":{\"at\":[\"00:30\"]}}}").
```

Elasticsearch parses schedule triggers into its schedule model and the Get Watch API writes them back in
the stored (non-normalized) form: `hourly.minute`, `daily.at` and the `on`/`in`/`at` fields of `weekly`,
`monthly` and `yearly` become arrays, a single `weekly`/`monthly`/`yearly` object becomes a one-element
array, week days and months become their cron keys (`"friday"` → `"FRI"`), month days become numbers
(`"last_day"` → `32`), and days, months and times are stored as sets. `trigger` is a plain
`jsontypes.Normalized` attribute, so every one of these rewrites is reported as a change. The watch is
created, but the resource is tainted and the next plan replaces it again.

## What Changes

- `trigger` uses `customtypes.JSONWithDefaultsType[map[string]any]` with its own canonicalization function
  instead of `jsontypes.Normalized`. Semantic equality canonicalizes both the prior and the new value into
  the form Elasticsearch stores before comparing them.
- `fromAPIModel` keeps storing the Get Watch trigger as returned; when the values are semantically equal the
  Framework keeps the practitioner's JSON in state, as for `input`/`condition`/`actions`/`transform`.
- Values the provider cannot interpret (unknown day names, non-schedule triggers, `cron`, `interval`) are
  left as written, so real changes and Elasticsearch validation errors still surface.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `elasticsearch-watch`: `trigger` gets semantic equality for the schedule forms Elasticsearch rewrites
  (new REQ-032); REQ-031 no longer requires `trigger` to stay `jsontypes.Normalized`.

## Impact

- **Changed code**: `internal/elasticsearch/watcher/watch/schema.go`, `models.go`; new
  `trigger_schedule.go`.
- **Tests**: unit tests in `trigger_schedule_test.go`; acceptance test
  `TestResourceWatch_triggerScheduleShorthand` (daily `at` string, single weekly object with a day name).
- **State**: the attribute stays a string; existing state is read unchanged, no state upgrade.
- **Docs**: the `trigger` attribute description mentions the shorthand handling.
- **Out of scope**: defaults Elasticsearch fills for omitted schedule fields (for example `weekly.on`
  defaulting to Monday). Omitting them still shows a diff, as today.
