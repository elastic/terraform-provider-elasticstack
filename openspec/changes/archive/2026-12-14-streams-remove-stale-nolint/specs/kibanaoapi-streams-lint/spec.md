## ADDED Requirements

### Requirement: No unused `//nolint` directives in the Streams API client

`internal/clients/kibanaoapi/streams.go` SHALL NOT carry a `//nolint` directive that `golangci-lint`'s
`nolintlint` linter reports as unused (i.e. a directive naming a linter that has no suppressed
finding at that line). The `Settings` field of `StreamIngestSettings` (`streams.go:69`) SHALL NOT
carry a `//nolint:modernize` directive or an `omitempty` JSON tag option, so the line needs no
suppression under any `golang.org/x/tools` version.

#### Scenario: `nolintlint` passes for `streams.go`

- **GIVEN** `golangci-lint` runs with `nolintlint` and `modernize` enabled, as configured in
  `.golangci.yaml`
- **WHEN** it lints `internal/clients/kibanaoapi/streams.go`
- **THEN** it SHALL report no "directive is unused" finding for any `//nolint` comment in the file

#### Scenario: `Settings` field has no stale suppression

- **GIVEN** the `StreamIngestSettings` field declaration in `StreamIngest`
- **WHEN** reading `internal/clients/kibanaoapi/streams.go:69`
- **THEN** the line SHALL read exactly `Settings     StreamIngestSettings
  \`json:"settings"\`` with no trailing `//nolint` comment
- **AND** the marshaled JSON for the field SHALL be unchanged, because `omitempty` never omitted a
  struct-typed value (`modernize`'s `omitzero` analyzer reports it on `x/tools` v0.53.0 but not v0.54.0)

#### Scenario: `modernize` passes for `streams.go` on both `x/tools` versions

- **GIVEN** `golangci-lint` v2.16.0 with the custom plugin built against `golang.org/x/tools` v0.53.0
  or v0.54.0
- **WHEN** it lints `internal/clients/kibanaoapi/streams.go`
- **THEN** it SHALL report no `modernize` finding and no unused-directive finding for line 69
