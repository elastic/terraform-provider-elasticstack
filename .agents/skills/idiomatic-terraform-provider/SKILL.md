---
name: idiomatic-terraform-provider
description: Checklist for reviewing Terraform Plugin Framework resources and data sources in this provider. Use when reviewing a pull request that changes schema, plan, state, read, import or diagnostics code.
---

# Idiomatic Terraform provider review checklist

Sources: `dev-docs/high-level/coding-standards.md` and the reference resource
`internal/elasticsearch/security/systemuser`. Report an item only when the diff breaks it and you can
give the config, what Terraform does, and what it should do.

- **Schema vs state**: every attribute the API can return that the user did not set is `Computed`.
  `Optional` without `Computed` plus an API default causes "Provider produced inconsistent result".
  `Computed` values that never change after create need `UseStateForUnknown()`.
- **Null vs empty vs unknown**: an unset attribute is null, not `""`, `[]` or `{}`. Read must map an
  API empty value back to what the config said, or the plan shows a diff forever. Use
  `typeutils.IsKnown(v)` before using a value; never treat unknown as a real value.
- **Defaults and plan modifiers**: prefer schema `Default` over code that fills values in Create.
  `RequiresReplace` on attributes the API cannot update; no replace on attributes it can.
- **State after writes**: build final state from a read after create/update, not from the write
  response (coding-standards). The read must tolerate 404 by removing the resource from state.
- **Import**: `ImportState` sets every attribute Read needs; an imported resource must plan clean
  against the matching config.
- **Drift**: values the server normalises (JSON, durations, ordering) use the repo's custom types
  (`jsontypes.NormalizedType`, `customtypes.DurationType`); lists whose order the API does not
  keep should be sets.
- **Diagnostics, not panics**: `resp.Diagnostics.AddError(summary, detail)` and return; collect
  diagnostics from `Get`/`Set` calls and check `HasError()` before continuing.
