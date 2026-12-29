## 1. Guard the nil `JSON400` in `Uninstall`

- [ ] 1.1 `internal/clients/fleet/packages.go`, `Uninstall`'s `http.StatusBadRequest` case: replace

      ```go
      msg := resp.JSON400.Message
      if msg == fmt.Sprintf("%s is not installed", name) {
          return nil
      }
      ```

      with

      ```go
      // JSON400 is nil when the response Content-Type is not JSON.
      if resp.JSON400 != nil && resp.JSON400.Message == fmt.Sprintf("%s is not installed", name) {
          return nil
      }
      ```

      The following `return diagutil.ReportUnknownHTTPError(resp.StatusCode(), resp.Body)` line is
      unchanged and now also handles the nil-`JSON400` case.
- [ ] 1.2 Do not change the `http.StatusOK`, `http.StatusNotFound`, or `default` branches of
      `Uninstall`, any other function in `packages.go`, or any other file.

## 2. Tests proving the fix

- [ ] 2.1 Add `TestUninstall_NonJSON400ReturnsDiagnostic` to
      `internal/clients/fleet/packages_test.go`: an `httptest.NewServer` handler that sets
      `Content-Type: text/plain`, writes HTTP 400, and writes a plain-text body (e.g. "bad
      gateway-ish plain text body"); call `Uninstall` against a client built with this package's
      existing test-client helper; assert (with `require.NotPanics`) that it does not panic, that
      the returned diagnostics has an error, and that the diagnostic's summary contains `"HTTP 400"`
      and its detail contains the served body text. Run this test against the code *before* task 1.1
      to confirm it panics today, then confirm it passes after the fix.
- [ ] 2.2 Add `TestUninstall_JSON400NotInstalledIsIgnored` to the same file: an `httptest.NewServer`
      handler that sets `Content-Type: application/json`, writes HTTP 400, and writes
      `{"statusCode":400,"error":"Bad Request","message":"<name> is not installed"}` for the package
      name used in the test call; call `Uninstall`; assert the returned diagnostics has no error.
      Confirm this passes both before and after task 1.1 (it is not the panic repro; it guards the
      preserved success-path semantics).
- [ ] 2.3 Run `go test ./internal/clients/fleet/... -run TestUninstall -v` and confirm both new tests
      pass together with the existing `Uninstall` tests in this file.

## 3. Specs, validation and delivery

- [ ] 3.1 The delta spec
      `openspec/changes/fix-fleet-uninstall-nil-json400/specs/fleet-uninstall-nil-json400-safety/spec.md`
      documents the new capability's requirement and scenarios. Keep it in step with task 1.
- [ ] 3.2 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate
      fix-fleet-uninstall-nil-json400 --type change` and fix any reported problem.
- [ ] 3.3 Implementation PR: run `make build` and `go test ./internal/clients/fleet/...` on a clean
      tree (PR #5664 already does this; re-run after rebasing if needed).
- [ ] 3.4 Implementation PR: note in the PR description that this is scoped to the single
      `Uninstall`/`JSON400` call site per the human direction, and that a broader sweep for other
      unguarded `resp.JSON4xx.`/`resp.JSON5xx.` dereferences (mentioned in the issue body) is
      explicitly out of scope for this change.
- [ ] 3.5 Implementation PR: run `openspec-verify-change` and apply the `verify-openspec` label (or
      run `openspec-sync-specs` and `openspec-archive-change`) so the new
      `fleet-uninstall-nil-json400-safety` capability lands in `openspec/specs/` and the change is
      archived.
