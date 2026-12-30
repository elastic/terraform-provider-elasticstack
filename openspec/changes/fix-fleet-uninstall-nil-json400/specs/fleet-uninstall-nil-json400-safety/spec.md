## Purpose

`Uninstall` in `internal/clients/fleet/packages.go` reads `resp.JSON400.Message` on an HTTP 400
response to detect the "package is not installed" case, which it treats as success. This capability
guarantees that `Uninstall` handles a nil `resp.JSON400` before dereferencing it, so that an HTTP 400
for which the generated call returned no error but left `JSON400` nil produces the existing
unknown-HTTP-error diagnostic instead of a provider panic, while the not-installed success path is
preserved.

## ADDED Requirements

### Requirement: Uninstall guards against nil JSON400 on HTTP 400

`Uninstall` SHALL check whether `resp.JSON400` is `nil` before reading `resp.JSON400.Message` in its
`http.StatusBadRequest` branch, and SHALL NOT panic when it is nil. `Uninstall`'s behavior for
`http.StatusOK`, `http.StatusNotFound`, and any other status is unchanged by this requirement. See
scenarios below for the nil, not-installed, and other-message cases.

#### Scenario: Non-JSON 400 returns a diagnostic instead of panicking

- **GIVEN** `DeleteFleetEpmPackagesPkgnamePkgversionWithResponse` returns HTTP 400 with
  `Content-Type: text/plain` and a plain-text body, and no error, so `resp.JSON400` is nil
- **WHEN** `Uninstall` is called for that package
- **THEN** it SHALL return diagnostics where `diags.HasError()` is true, with the HTTP status code and
  the raw body surfaced in the diagnostic
- **AND** it SHALL NOT panic

#### Scenario: JSON 400 reporting the package as not installed is treated as success

- **GIVEN** `DeleteFleetEpmPackagesPkgnamePkgversionWithResponse` returns HTTP 400 with
  `Content-Type: application/json` and body
  `{"statusCode":400,"error":"Bad Request","message":"<name> is not installed"}` for the package named
  `<name>`
- **WHEN** `Uninstall` is called for that package
- **THEN** it SHALL return no error diagnostics

#### Scenario: JSON 400 with a different message still returns a diagnostic

- **GIVEN** `DeleteFleetEpmPackagesPkgnamePkgversionWithResponse` returns HTTP 400 with
  `Content-Type: application/json` and a body whose `message` field does not match
  `"<name> is not installed"`
- **WHEN** `Uninstall` is called for that package
- **THEN** it SHALL return diagnostics where `diags.HasError()` is true
- **AND** the diagnostic SHALL contain HTTP 400 and the raw body

#### Scenario: Non-400 statuses unchanged

- **GIVEN** `DeleteFleetEpmPackagesPkgnamePkgversionWithResponse` returns HTTP 404, or HTTP 500 with a
  body
- **WHEN** `Uninstall` is called for that package
- **THEN** for 404 it SHALL return no error diagnostics
- **AND** for 500 it SHALL return an error diagnostic containing the status code and the body
