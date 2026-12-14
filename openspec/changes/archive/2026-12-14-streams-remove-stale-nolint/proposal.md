## Why

`golangci-lint` is failing on `main` and on PRs (e.g.
https://github.com/elastic/terraform-provider-elasticstack/actions/runs/49204433080/job/151369339056?pr=5599):

```
internal/clients/kibanaoapi/streams.go:69:64: directive `//nolint:modernize` is unused for linter "modernize" (nolintlint)
```

**Root cause:** `internal/clients/kibanaoapi/streams.go:69` carries a `//nolint:modernize` directive on
the `Settings` field of `StreamIngestSettings`:

```go
Settings     StreamIngestSettings `json:"settings,omitempty"` //nolint:modernize
```

The `nolintlint` linter (enabled in `.golangci.yaml`) flags any `//nolint` directive that suppresses
nothing, because the underlying linter it names no longer reports a finding on that line. Here, the
`modernize` linter (also enabled) does not flag this field at all, so the directive is dead weight —
and `nolintlint` fails the build specifically because the directive exists without a matching
finding to suppress. This blocks `make check-lint` in the `lint` job (`ci-build-lint-test`) for every
PR, including unrelated ones, until it is removed.

Other `//nolint:modernize` directives in the repository (e.g.
`internal/kibana/alerting_v2/rule/artifact_data_type.go:74`,
`internal/kibana/agentbuilderagent/access_control_unit_test.go:48`,
`internal/utils/typeutils/tfsdk_reflect_test.go:54`) are unaffected — each of those actually
suppresses a live `modernize` finding and carries an explanatory comment. Only the directive at
`streams.go:69` is stale.

## What Changes

- Delete the trailing `//nolint:modernize` comment on the `Settings` field of `StreamIngestSettings`
  in `internal/clients/kibanaoapi/streams.go:69`, per explicit human direction on the triggering
  issue, **and** drop `omitempty` from the field's JSON tag (`json:"settings"`). Removing only the
  comment is not sufficient: the directive is unused only on `golang.org/x/tools` v0.54.0 (the bump in
  #5599). On v0.53.0, which `main` still uses, `modernize` reports `omitzero: Omitempty has no effect
  on nested struct fields` once the directive is gone. `omitempty` never omits a struct-typed value,
  so dropping it does not change the marshaled JSON, and the line is clean under both versions.
- No other line in `streams.go`, no other `//nolint` directive anywhere else in the repository, and
  no `.golangci.yaml` setting changes as part of this change.

## Out of Scope

- Any other `//nolint` directive in the repository (the three listed above under Why are live and
  are not touched).
- Any change to `.golangci.yaml` linter configuration, including `modernize` or `nolintlint`
  settings.
- Any change to `StreamIngestSettings`'s fields, JSON tags (other than removing the trailing
  comment), or the behavior of the Streams API client in `internal/clients/kibanaoapi/streams.go`.
- Any change to the `lint` job or any other job in `.github/workflows/provider.yml`. The job already
  runs `make check-lint`; this change makes that existing check pass again, without modifying the
  workflow.

## Capabilities

### New Capabilities

- `kibanaoapi-streams-lint`: a narrow capability asserting that
  `internal/clients/kibanaoapi/streams.go` carries no `//nolint` directive that `nolintlint` reports
  as unused, starting with the `Settings` field's stale `//nolint:modernize` directive.

### Modified Capabilities

_None._

## Impact

- `internal/clients/kibanaoapi/streams.go`: one line changes — the trailing `//nolint:modernize`
  comment on the `Settings` field is deleted. No other file changes.
- Restores a passing `lint` job / `make check-lint` for `ci-build-lint-test`, unblocking PRs that are
  currently failing solely due to this stale directive.
