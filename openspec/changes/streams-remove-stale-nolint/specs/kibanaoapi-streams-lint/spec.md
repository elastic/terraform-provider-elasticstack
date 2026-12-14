## ADDED Requirements

### Requirement: No unused `//nolint` directives in the Streams API client

`internal/clients/kibanaoapi/streams.go` SHALL NOT carry a `//nolint` directive that `golangci-lint`'s
`nolintlint` linter reports as unused (i.e. a directive naming a linter that has no suppressed
finding at that line). The `Settings` field of `StreamIngestSettings` (`streams.go:69`) SHALL NOT
carry a `//nolint:modernize` directive, since the `modernize` linter does not flag that field.

#### Scenario: `nolintlint` passes for `streams.go`

- **GIVEN** `golangci-lint` runs with `nolintlint` and `modernize` enabled, as configured in
  `.golangci.yaml`
- **WHEN** it lints `internal/clients/kibanaoapi/streams.go`
- **THEN** it SHALL report no "directive is unused" finding for any `//nolint` comment in the file

#### Scenario: `Settings` field has no stale suppression

- **GIVEN** the `StreamIngestSettings` field declaration in `StreamIngest`
- **WHEN** reading `internal/clients/kibanaoapi/streams.go:69`
- **THEN** the line SHALL read exactly `Settings     StreamIngestSettings
  \`json:"settings,omitempty"\`` with no trailing `//nolint` comment
- **AND** the field's JSON tag (`json:"settings,omitempty"`) SHALL be unchanged
