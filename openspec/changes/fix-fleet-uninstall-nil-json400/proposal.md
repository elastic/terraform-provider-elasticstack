## Why

Issue #5652: `Uninstall` in `internal/clients/fleet/packages.go` handles the `http.StatusBadRequest`
case by reading `resp.JSON400.Message` directly:

```go
case http.StatusBadRequest:
	msg := resp.JSON400.Message
	if msg == fmt.Sprintf("%s is not installed", name) {
		return nil
	}
	return diagutil.ReportUnknownHTTPError(resp.StatusCode(), resp.Body)
```

The generated `kbapi` client leaves `resp.JSON400` nil, without returning an error, whenever the HTTP
status is 400 but the response `Content-Type` is not JSON (for example a proxy or load balancer in
front of Kibana returning a plain-text 400). `resp.JSON400.Message` then dereferences a nil pointer and
the provider panics instead of reporting the error — the same bug class as #5640 (nil `JSON200` on the
success path), here on the 400 error path for this one call site.

## What Changes

- In `Uninstall` (`internal/clients/fleet/packages.go`), guard the `http.StatusBadRequest` branch so
  the "is not installed" comparison only runs when `resp.JSON400` is non-nil:
  `if resp.JSON400 != nil && resp.JSON400.Message == fmt.Sprintf("%s is not installed", name))`. When
  `resp.JSON400` is nil (non-JSON 400) or the message doesn't match, fall through to the existing
  `diagutil.ReportUnknownHTTPError(resp.StatusCode(), resp.Body)` call, unchanged.
- No other branch of `Uninstall` (`http.StatusOK`, `http.StatusNotFound`, `default`), no other
  function in `packages.go`, and no other file changes. Per the human direction for this issue, this
  change is scoped to this one call site only — not the broader repo-wide sweep for other
  `resp.JSON4xx.`/`resp.JSON5xx.` dereferences mentioned in the issue body.
- Add `TestUninstall_NonJSON400ReturnsDiagnostic`: serve HTTP 400 with `Content-Type: text/plain` and
  a plain-text body; assert `Uninstall` does not panic, returns an error diagnostic, and the
  diagnostic's summary/detail surface the HTTP status and raw body (via `ReportUnknownHTTPError`).
  This test panics today and passes after the fix.
- Add `TestUninstall_JSON400NotInstalledIsIgnored`: serve HTTP 400 with `Content-Type: application/json`
  and body `{"statusCode":400,"error":"Bad Request","message":"<name> is not installed"}`; assert
  `Uninstall` returns no error diagnostics. This pins down that the existing "not installed is success"
  behavior is preserved by the nil guard.
- No new resources, data sources, or schema changes.

## Capabilities

### New Capabilities

- `fleet-uninstall-nil-json400-safety`: `Uninstall` in `internal/clients/fleet/packages.go` MUST guard
  against `resp.JSON400` being nil before reading `resp.JSON400.Message` on an HTTP 400 response, so
  that a non-JSON 400 produces the existing unknown-HTTP-error diagnostic (status and body) instead of
  a panic, while a JSON 400 reporting the package as not installed continues to be treated as success.

### Modified Capabilities

- None. This is a panic-to-diagnostic bug fix in the internal client layer; it does not change any
  resource or data source's documented schema or behavior contract beyond making the existing "not
  installed is a no-op" and "unknown error surfaces a diagnostic" behaviors reachable on this one
  previously-panicking path.

## Impact

- **Code**: `internal/clients/fleet/packages.go` — `Uninstall`'s `http.StatusBadRequest` branch gains
  a nil guard. No signature changes.
- **Tests**: `internal/clients/fleet/packages_test.go` gains
  `TestUninstall_NonJSON400ReturnsDiagnostic` and `TestUninstall_JSON400NotInstalledIsIgnored`.
- **Users**: Zero behavior change on the success path (`http.StatusOK`), the not-found path
  (`http.StatusNotFound`), or the JSON-400-not-installed path. On the failure path this change fixes
  (a 400 response that isn't JSON), users get the provider's existing "unexpected status code"
  diagnostic (with status and body) instead of a crash.
- **No schema, resource, data source, or state changes.**
- **Implementation**: already drafted in PR #5664 (draft, branch `fix/5652-deletepackage-nil-json400`);
  this proposal documents that existing implementation rather than designing a new one.
