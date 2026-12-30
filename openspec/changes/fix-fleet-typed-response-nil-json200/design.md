## Context

`internal/clients/kibanaoapi/responses.go` defines two generic helpers used throughout
`internal/clients/fleet/` to turn a `kbapi`-generated typed HTTP response into either a result or a
Plugin Framework diagnostic:

```go
func HandleGetTypedResponse[T any](statusCode int, body []byte, extract func() *T) (*T, diag.Diagnostics)
func HandleMutateTypedResponse[T any](statusCode int, body []byte, extract func() *T, successCodes ...int) (*T, diag.Diagnostics)
```

Both call `extract()` only when `statusCode` is a success code, then check `result == nil` to return

```go
diag.Diagnostics{diag.NewErrorDiagnostic(
    "Failed to parse response",
    "API returned success status but response body was nil or not JSON",
)}
```

`kbapi`'s generated clients leave a response's `JSON200` field nil, without returning an error, when the
HTTP status is 200 but the `Content-Type` is not JSON (an HTTP 200 with a JSON `Content-Type` and an
invalid body instead makes the parser return an error, which callers already surface via
`FrameworkDiagFromError`) — the signal for exactly this case (a reverse proxy, a captive
portal, or an expired-session login page can all return HTTP 200 with an HTML body).

Most callers in `internal/clients/fleet/` pass a callback of the shape:

```go
func() *kbapi.FleetProxyItem { return &resp.JSON200.Item }
```

`resp.JSON200` has type `*kbapi.SomeResponseStruct`. When it is nil, evaluating `&resp.JSON200.Item`
does not return a nil pointer that the helper's `result == nil` check could catch — it panics
immediately, inside the callback. This was confirmed with a minimal repro:

```go
type Item struct{ Name string }
type Resp struct {
    Dummy string
    Item  Item
}
func extract(r *Resp) *Item { return &r.Item }

var r *Resp
p := extract(r) // panics here: "invalid memory address or nil pointer dereference"
```

The panic trace points at the `return &r.Item` line itself, not at a later dereference of `p`. Go
inserts an implicit nil-pointer check whenever a struct field is selected through a pointer —
including when only the field's address is being taken — specifically so that code like this can't
silently produce an invalid, non-nil-looking pointer from a nil base (which taking the raw address
without the check would do whenever the field's offset is non-zero). So `HandleGetTypedResponse` /
`HandleMutateTypedResponse` never get a chance to run their nil check: the callback itself crashes
first, and the crash propagates as a Terraform provider panic (SIGSEGV) instead of a diagnostic.

Two places in the same package already avoid this correctly, and are the template for the fix:

```go
// internal/clients/fleet/packages.go, GetPackage
return kibanaoapi.HandleGetTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.KibanaHTTPAPIsGetPackageInfo {
    if resp.JSON200 == nil {
        return nil
    }
    return &resp.JSON200.Item
})
```

```go
// internal/clients/fleet/managed_integration.go, all three call sites
result, diags := kibanaoapi.HandleMutateTypedResponse(resp.StatusCode(), resp.Body, func() *kbapi.KibanaHTTPAPIsManagedIntegration {
    if resp.JSON200 == nil {
        return nil
    }
    return &resp.JSON200.Item
})
```

`grep -rnE '&[a-zA-Z]+\.JSON200\.(Item|Items)' internal` (the issue's own repro command) currently
returns 22 matches in total: the 18 unguarded callback sites enumerated in `proposal.md` and
`tasks.md`, plus `GetPackage` and the three already-guarded managed-integration callbacks. The grep
matches the address-of shape whether or not it is guarded, so it is not a detector for the unsafe
pattern and its count will stay 22 after the fix. It also only matches the callback shape. A wider audit of `resp.JSON200` uses in non-test code
under `internal/` and `provider/` found a second shape in other packages: a status-only check
(`HandleStatusResponse` / `StatusCode() != 200`) followed by an unguarded `resp.JSON200.<Field>` or
`*resp.JSON200`. Those sites are listed in `proposal.md` under "Additional sites".

## Goals / Non-Goals

**Goals:**
- Every extract callback passed to `HandleGetTypedResponse` / `HandleMutateTypedResponse` in
  `internal/clients/fleet/` guards `resp.JSON200 == nil` before taking the address of one of its
  fields, matching the style already used in `packages.go` / `managed_integration.go`.
- A 200 response for which the generated call returns no error but leaves `JSON200` nil (e.g. a non-JSON `Content-Type`) now reaches an error diagnostic (never a panic) at every
  callback site and every additional site, proven by one unit test per affected exported function that reproduces the
  panic today and passes after the fix.
- Zero change to behavior on any other path: success responses, 404s (`HandleGetTypedResponse`),
  non-success statuses (`diagutil.ReportUnknownHTTPError`), and the conflict-retry wrapping in
  `kibanautil.ConflictRetry` for the mutate call sites are all untouched.

**Non-Goals:**
- Changing `HandleGetTypedResponse` / `HandleMutateTypedResponse` themselves (for example, moving the
  nil guard into the generic helper via reflection). The callback-level guard is the existing,
  already-reviewed pattern in this codebase (`packages.go`, `managed_integration.go`); introducing a
  second mechanism for the same problem would be inconsistent for no benefit.
- A lint rule enforcing this pattern automatically. The issue notes this is tracked separately
  ("A lint rule for this pattern is tracked in the lint/test-helpers issue").
- Any new Terraform resource, data source, or schema attribute.
- Any change to redirect handling, authentication, or how the HTTP client decides a response is
  JSON — this change only fixes what happens after `kbapi` has already decided `JSON200` is nil.

## Decisions

### 1. Fix at the callback, not the generic helper

Add `if resp.JSON200 == nil { return nil }` as the first line of each of the 18 callbacks, unchanged
otherwise. This mirrors the two existing call sites exactly and keeps the diff mechanical and
reviewable: each hunk is a 3-line addition with no other logic change.

Alternative considered — make `HandleGetTypedResponse` / `HandleMutateTypedResponse` take `*T`
(the pre-extracted struct, e.g. `resp.JSON200`) instead of a `func() *T` callback, for a type whose
nil-ness the generic helper could check directly before any field access happens in caller code.
Rejected for this change: it would change every call site's call signature (not just the 18 broken
ones), including the ones already correct, and would touch the shared helper's public signature used
elsewhere in the codebase — larger surface area and more risk than the human direction ("keep this to
the fix") calls for. Worth considering separately alongside the tracked lint rule, which is explicitly
out of scope here.

### 2. One unit test per affected function, using the existing non-JSON-200 pattern

`internal/clients/fleet/agent_policy_test.go` already has
`TestGetAgentPolicyByName_NonJSON200ReturnsDiagnostic`, which serves `Content-Type: text/plain` with a
`not-json` body via `httptest.NewServer`, builds a client with the package's `newTestClient(t, srv)`
helper (`internal/clients/fleet/fleet_test.go`), and asserts `diags.HasError()` with a nil result.
The non-JSON `Content-Type` is a required precondition: with a JSON `Content-Type` and an invalid body the
generated parser returns an error and the callback is never reached. That exact shape is reused for all 18 new tests: same server handler shape, same assertions, one test
function per exported function named `Test<FuncName>_NonJSON200ReturnsDiagnostic` for consistency
with the existing name. Each new test, run against the current `main`, panics (crashes the test
binary) before this change and passes after it — the proof the issue's "Proof" section asks for.

`CreateAgentPolicy` / `UpdateAgentPolicy` / the other mutate-wrapped functions go through
`kibanautil.ConflictRetry`, which only retries on HTTP 409; a 200 with a non-JSON `Content-Type` is not a 409,
so the retry wrapper calls the inner closure exactly once and the test doesn't need to account for
retries.

### 3. Scope: 18 callbacks plus the status-then-dereference sites

The 18 callbacks (all in `internal/clients/fleet/`) keep the callback guard so the existing "Failed to
parse response" text is preserved. The additional sites use `diagutil.UnwrapJSON200`
(`internal/diagutil/http.go`), which already exists for the status-check-then-dereference shape; its
message is "Failed to parse <entity> response". Every additional site succeeds on HTTP 200, so
`UnwrapJSONStatus` (for 201 and similar) is not needed. `maintenance_window` is the one exception to
`UnwrapJSON200`: `kibanaoapi.CreateMaintenanceWindow` returns the whole response, so the helper's
nil check cannot see a nil `JSON200`; its callback gets the guard instead, and
`create.go` needs no change.

`space_settings.go:49` was audited and needs no change: its callback already returns nil when
`resp.JSON200 == nil`, and `Item` is a struct value (not a pointer), so line 49 is only reachable
with a non-nil `JSON200`. `internal/acctest/fleet_download_source.go:57` is test-only and out of
scope.

## Risks / Trade-offs

- **Mechanical, repetitive diff across 11 files** — the fix is intentionally the same 3-line pattern
  18 times rather than a shared abstraction, per Decision 1. This is consistent with the existing
  code (two different authors already independently wrote the same guard in `packages.go` and
  `managed_integration.go`), and keeps the change reviewable and low-risk, at the cost of not
  preventing a future new call site from reintroducing the bug — mitigated by the separately tracked
  lint rule.
- **Test count** — about 30 near-identical unit tests add some maintenance surface, but each one pins down
  a real call site that was previously untested for this failure mode and currently panics; collapsing
  them into a single table-driven test across packages isn't practical here because each function
  lives in a different file/package-internal scope with its own request/response shapes.
