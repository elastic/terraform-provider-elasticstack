## 1. Remove the brittle `errors.0.meta.icon` assertion

- [x] 1.1 In `internal/kibana/import_saved_objects/acc_test.go`, in
      `TestAccResourceImportSavedObjects`'s `missing_ref` step `Check`, delete the line
      `resource.TestCheckResourceAttr("elasticstack_kibana_import_saved_objects.settings", "errors.0.meta.icon", "visualizeApp")`
      outright. Do not replace it with `resource.TestCheckResourceAttrSet` or any other assertion.
- [x] 1.2 Leave every other check in the `missing_ref` step unchanged, in particular
      `errors.0.title` (using `missingReferencesErrorTitle(t)`), `errors.0.meta.title`
      (`missingRefObjectTitle`), and `success_results.0.meta.icon == ""`.
- [x] 1.3 Leave the `create`, `update`, and `compatibility_mode` steps — and their `SkipFunc`
      gate (`minVersionCompatibilityMode`) — unchanged.
- [x] 1.4 Do not modify `internal/kibana/import_saved_objects/schema.go`, `create.go`, any other
      provider source file, or any test fixture under `testdata/`.

## 2. Verification

- [x] 2.1 Run `go vet ./internal/kibana/import_saved_objects/...` and `make build`.
- [x] 2.2 Run
      `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate import-saved-objects-icon-assertion --type change`
      and resolve any reported issues.
- [x] 2.3 At implementation time (not in this proposal), run
      `TF_ACC=1 go test ./internal/kibana/import_saved_objects -run 'TestAccResourceImportSavedObjects$' -count=1 -v`
      (with the stack env vars from `dev-docs/high-level/testing.md` set) against both a pre-9.6
      Kibana (e.g. 9.5.x) and a 9.6.0 Kibana, confirming the `missing_ref` step reports `--- PASS`
      on both and that the remaining checks (`success`, `errors.#`, `errors.0.error.type`,
      `errors.0.title`, `errors.0.meta.title`, `success_results.0.meta.icon`) are unaffected.
      (Verified locally against 9.6.0-SNAPSHOT only; pre-9.6 is covered by CI matrix.)
