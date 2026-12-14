## Why

`TestAccResourceImportSavedObjects` (`internal/kibana/import_saved_objects/acc_test.go`) fails on
Elastic Stack 9.6.0, including on every re-run:

```
Step 3/4 error: Check 10/16 error: elasticstack_kibana_import_saved_objects.settings:
Attribute 'errors.0.meta.icon' expected "visualizeApp", got "chartMix"
```

**Root cause:** the `missing_ref` step's `errors.0.meta.icon` assertion at `acc_test.go:109` hardcodes
`"visualizeApp"` for the fixture's legacy "histogram" visualization object. `elastic/kibana#297408`
replaced each saved object type's `AppIcon` with an EUI glyph; the same visualization type reports
`"chartMix"` from Kibana 9.6.0 onward. `errors[].meta.icon` is Kibana-runtime presentation metadata
with no documented contract (the Saved Objects Import API reference documents only the top-level
response fields, not `errors[].meta`) and no provider-side logic depends on it — the provider's
schema stores it as a plain computed string, copied through verbatim from the API response
(`internal/kibana/import_saved_objects/schema.go:104-109,120-125`; `create.go:136-137`). This is a
test-assertion bug, not a provider defect.

## What Changes

- In `internal/kibana/import_saved_objects/acc_test.go`, remove the
  `resource.TestCheckResourceAttr(..., "errors.0.meta.icon", "visualizeApp")` line from the
  `missing_ref` step's `Check`. The check is deleted outright, not replaced with
  `resource.TestCheckResourceAttrSet` or any other assertion.
- No other change to that test: `errors.0.title`, `errors.0.meta.title`, and the
  `compatibility_mode` step's `SkipFunc` gate are left exactly as they are.
- `success_results.0.meta.icon == ""` (the `config` object type's icon in the same step) is
  unaffected and keeps asserting the empty string — `kibana#297408` did not touch the `config` type.
- No change to the provider schema, `create.go`, or any other provider source file.
  `errors[].meta.icon` remains a computed string passed through from Kibana unmodified.

The `missing_ref` step exists to prove that a partially-successful import (one object imports, one
fails on a missing reference) surfaces as a structured, non-error result rather than a provider
crash. That goal is already fully covered by the step's other checks: `success = false`,
`errors.# = 1`, `errors.0.error.type` set, `errors.0.title`, and `errors.0.meta.title`. None of those
depend on the icon value.

Not breaking: this is an acceptance-test-only change. No Terraform schema, resource behavior, or
version-support contract of `elasticstack_kibana_import_saved_objects` changes.

## Out of Scope

- `success_results.0.meta.icon == ""` (line 114) — not touched by `kibana#297408`, stays as is.
- A version-gated expected icon value (`"visualizeApp"` below some boundary, `"chartMix"` at/above
  it) — considered and rejected per human direction in favor of deleting the assertion outright,
  since the icon value is not part of any documented or provider-enforced contract and a version
  gate would need ongoing maintenance for a field the test doesn't otherwise need.
- Replacing the deleted check with `resource.TestCheckResourceAttrSet` to confirm the attribute is
  still populated — explicitly rejected per human direction; `errors.0.meta.title` already confirms
  `meta` is populated and typed correctly for this object.
- Any change to `internal/kibana/import_saved_objects/schema.go`, `create.go`, or
  `generated/kbapi`.
- Investigating why Kibana 9.6.0 changed the icon (EUI icon registry internals).

## Capabilities

### New Capabilities

_None — this adds an acceptance-test-assertion requirement to the existing
`acceptance-test-isolation` test-practices capability._

### Modified Capabilities

- `acceptance-test-isolation`: adds REQ-ACC-006, requiring `TestAccResourceImportSavedObjects` to
  not assert an exact `errors.0.meta.icon` value in its `missing_ref` step.

## Impact

- `internal/kibana/import_saved_objects/acc_test.go`: one line removed from the `missing_ref`
  step's `Check` in `TestAccResourceImportSavedObjects`. No other test, fixture, or non-test file
  changes.
