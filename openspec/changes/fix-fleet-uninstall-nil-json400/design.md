## Context

`internal/clients/fleet/packages.go`'s `Uninstall` calls the generated
`DeleteFleetEpmPackagesPkgnamePkgversionWithResponse` and switches on `resp.StatusCode()`:

```go
switch resp.StatusCode() {
case http.StatusOK:
	return nil
case http.StatusBadRequest:
	msg := resp.JSON400.Message
	if msg == fmt.Sprintf("%s is not installed", name) {
		return nil
	}
	return diagutil.ReportUnknownHTTPError(resp.StatusCode(), resp.Body)
case http.StatusNotFound:
	return nil
default:
	return diagutil.ReportUnknownHTTPError(resp.StatusCode(), resp.Body)
}
```

`kbapi`'s generated clients leave a typed response field (here `JSON400`) nil, without returning an
error, when the HTTP status matches but the response `Content-Type` is not JSON — the same mechanism
already fixed for `JSON200` success responses in `openspec/changes/fix-fleet-typed-response-nil-json200/`
(issue #5640). `Uninstall`'s `http.StatusBadRequest` branch reads `resp.JSON400.Message`
unconditionally, so a non-JSON 400 (for example from a proxy in front of Kibana) panics with a nil
pointer dereference instead of reaching the `ReportUnknownHTTPError` call three lines below, which
already exists specifically to handle this status code.

This is narrower than #5640: that change covered ~18+ call sites across multiple files for the
success-path (`JSON200`) shape. This issue is one call site, one error-status field (`JSON400`), found
during review of the #5640 fix and deliberately split out because the merged #5640 spec covers only
success-status fields, not error-status fields like `JSON400`.

## Goals / Non-Goals

**Goals:**
- `Uninstall`'s `http.StatusBadRequest` branch guards `resp.JSON400 == nil` before reading
  `resp.JSON400.Message`, so a non-JSON 400 reaches the existing `ReportUnknownHTTPError` diagnostic
  (status code and raw body) instead of panicking.
- The existing "JSON 400 saying the package is not installed is treated as success" behavior is
  unchanged and stays covered by a test.
- Zero change to any other branch of `Uninstall` or any other function in `packages.go`.

**Non-Goals:**
- The issue body also asks to "sweep the repo for other `resp.JSON4xx.` / `resp.JSON5xx.`
  dereferences without a nil check." The human direction for this issue ("Keep this to the fix" / "No
  new resources or schema changes") scopes this change to the one call site in `Uninstall` only. A
  repo-wide sweep for other unguarded error-status dereferences is out of scope here and would need
  its own issue/change if pursued.
- Changing `diagutil.ReportUnknownHTTPError`, `HandleStatusResponse`, or any other shared diagnostic
  helper.
- Any new Terraform resource, data source, or schema attribute.

## Decisions

### 1. Guard inline in the existing branch, matching the #5640 pattern

Change the branch to:

```go
case http.StatusBadRequest:
	// JSON400 is nil when the response Content-Type is not JSON.
	if resp.JSON400 != nil && resp.JSON400.Message == fmt.Sprintf("%s is not installed", name) {
		return nil
	}
	return diagutil.ReportUnknownHTTPError(resp.StatusCode(), resp.Body)
```

This combines the nil check and the message comparison into one condition (short-circuit evaluation
means `resp.JSON400.Message` is only read when `resp.JSON400 != nil`), and falls through to the
existing `ReportUnknownHTTPError` call for both the nil case and the "message doesn't match" case —
no new diagnostic path is introduced. This mirrors the guard style already used elsewhere in this
package for `JSON200` (`GetPackage`) and in the #5640 fix: check-then-return-nil, no new helper.

Alternative considered — extracting a small helper function (e.g. `isNotInstalledError(resp, name)
bool`) for the comparison. Rejected: a two-line inline condition doesn't need a named helper, and a
helper used from exactly one call site would add indirection without benefit, per this repo's
guidance against premature abstraction.

### 2. Two tests: the panic repro, and the preserved success path

`TestUninstall_NonJSON400ReturnsDiagnostic` serves HTTP 400 with `Content-Type: text/plain` and a
plain-text body. Before the fix this panics (nil pointer dereference on `resp.JSON400.Message`); after
the fix it asserts `diags.HasError()` is true and the diagnostic's summary/detail come from
`ReportUnknownHTTPError` (contain `"HTTP 400"` and the raw body text). This is the proof the issue asks
for.

`TestUninstall_JSON400NotInstalledIsIgnored` serves HTTP 400 with `Content-Type: application/json` and
a body matching Fleet's actual "not installed" shape
(`{"statusCode":400,"error":"Bad Request","message":"<name> is not installed"}`), and asserts no error
diagnostics. This exists so the fix's `&&` short-circuit can't accidentally regress the "not installed
is success" behavior while adding the nil guard — a mechanical two-line change still needs this
case pinned down since it touches the same condition.

Both tests use the package's existing `httptest.NewServer` + test-client-construction pattern already
used throughout `packages_test.go` (e.g. `newTestPackagesClient(t, srv)` as used by
`TestInstallPackage_allowOutdatedVersion` and similar tests in that file).

### 3. Relationship to PR #5664

The fix described above is already implemented in draft PR #5664
(`fix/5652-deletepackage-nil-json400`), which touches exactly `internal/clients/fleet/packages.go`
(the guard) and `internal/clients/fleet/packages_test.go` (the two tests above). This proposal
documents that existing implementation; no new design exploration is needed since the human direction
for this issue specifies the exact fix shape and test coverage.

## Risks / Trade-offs

- **Minimal diff, low risk** — a two-line change to one `switch` branch, isolated to one function.
  The main risk is accidentally changing the not-installed comparison's semantics, which is why a test
  (`TestUninstall_JSON400NotInstalledIsIgnored`) pins down the preserved behavior alongside the new
  panic-repro test.
- **Narrower scope than the issue body's "sweep the repo" ask** — accepted per the human direction,
  which explicitly keeps this change to the one call site. Any other unguarded `resp.JSON4xx.` /
  `resp.JSON5xx.` dereference found elsewhere is out of scope for this change.
