---
name: elastic-provider-tests
description: Author and review unit and acceptance tests for Elastic Stack Terraform provider resources and data sources. Load when writing or reviewing acc_test.go files, testdata HCL fixtures, version-gated tests, upgrade tests, plan/state checks, or unit tests.
---

# Elastic Stack Terraform Provider Tests

Repo-owned conventions and fidelity rules for unit and acceptance tests in `terraform-provider-elasticstack`.

## Structure & Fixtures

- **Acceptance test location:** Place acceptance tests in `acc_test.go` inside the entity package (`package <pkg>_test`).
- **Vanilla Terraform in `testdata/`:** Store HCL fixtures under `testdata/<TestName>/<step_description>/` (or `testdata/<TestName>/` for single-directory tests). Do not put inline HCL strings in Go tests.
  - Reference fixtures via `ConfigDirectory: acctest.NamedTestCaseDirectory("<step_description>")` (pass `""` for `testdata/<TestName>/`).
  - Pass dynamic values via `ConfigVariables: config.Variables{...}` paired with `variable` blocks in the `.tf` module.
- **Provider & pre-check wiring:**
  - Use `PreCheck: func() { acctest.PreCheck(t) }` and `ProtoV6ProviderFactories: acctest.Providers`.
  - Call `acctest.SkipIfNotAcceptanceTest(t)` first in any test that performs live-stack setup before `resource.Test(...)` (tokens, version probes, out-of-band API setup) so unit runs skip cleanly.
  - Reuse helpers in `internal/acctest/checks` (`KibanaResourceDestroyCheck`, `KibanaResourceDestroyCheckCompositeID`, `TestCheckResourceAttrJSONSubset`, `CheckUserCanAuthenticate`).
- **Unit tests:** Prefer table-driven tests with `t.Run(...)` and `testify` (`assert`, `require`).

## Required Acceptance Coverage

Every resource should cover:

1. **Create, Update, Delete:** Full CRUD lifecycle exercising *every* schema attribute (only features requiring unavailable external services may be omitted). Add `CheckDestroy` when the resource creates deletable backend state.
2. **Import:** Include an import step (`ImportState: true`, `ImportStateVerify: true`), limiting `ImportStateVerifyIgnore` strictly to attributes the API never returns (passwords, write-only secrets, client-only options).
3. **Cross-space (Kibana / Fleet):** Test managing the resource in a non-default space (`space_id` / `space_ids`) whenever space-scoped.
4. **Optional & nullable attribute lifecycles:** Explicitly exercise `unset -> empty -> set -> changed -> removed` transitions for optional/nullable fields and empty blocks (`{}`), using `acctest.AttributeLifecycleSteps` when available or explicit `resource.TestStep` sequences.
5. **Version-gated tests (`internal/versionutils`):**
   - Step-level gating: `SkipFunc: versionutils.CheckIfVersionIsUnsupported(minVer)` (plus `CheckIfVersionIsSupported(minVer)` for negative below-minimum steps, `CheckIfVersionMeetsConstraints`, `CheckIfNotServerless`).
   - Test-level gating: `versionutils.SkipIfUnsupported(t, minVer, versionutils.FlavorAny)` (or `FlavorStateful`, `FlavorServerless`, `SkipIfUnsupportedConstraints`, `SkipIfUnsupportedAnyConstraints`).
6. **Older-provider upgrade test:** When adding optional attributes or changing state/schema behavior on an existing resource, create the resource with the prior published provider via `ExternalProviders` and then upgrade to the current provider asserting an empty plan:

```go
Steps: []resource.TestStep{
    {
        ExternalProviders: map[string]resource.ExternalProvider{
            "elasticstack": {
                Source:            "elastic/elasticstack",
                VersionConstraint: "<prior-version>",
            },
        },
        ConfigDirectory: acctest.NamedTestCaseDirectory("create"),
        ConfigVariables: vars,
    },
    {
        ProtoV6ProviderFactories: acctest.Providers,
        ConfigDirectory:          acctest.NamedTestCaseDirectory("create"),
        ConfigVariables:          vars,
        ConfigPlanChecks: resource.ConfigPlanChecks{
            PreApply: []plancheck.PlanCheck{
                plancheck.ExpectEmptyPlan(),
            },
        },
        Check: resource.ComposeTestCheckFunc(
            resource.TestCheckResourceAttr(resourceAddr, "name", expectedName),
        ),
    },
}
```

## Test Fidelity & Anti-Patterns

- **Real Stack acceptance step for API/consistency fixes:** Any fix touching Elastic/Kibana response parsing, defaults, drift, or apply-time consistency MUST include an acceptance step against a live Stack. Unit mocks verify Go logic, not real Stack serialization or server defaults.
- **Never silently skip the changed path in default CI:** Do not gate the modified create/update path behind optional env vars or external keys absent in default keyless CI, where a silent skip produces false green results.
- **Import test whenever read-back uses state-preservation fallbacks:** Add an `ImportState` acceptance step on read-capable Stack versions to prove `Read` populates all readable attributes directly from the API rather than coasting on prior state.
- **Exercise real entrypoints in unit tests:** Unit tests must invoke actual Framework / `entitycore` entrypoints (`ModifyPlan`, envelope `Create`/`Read`/`Update`/`Delete`, `Schema`) rather than calling only private inner helpers that bypass decoding, plan modifiers, timeouts, or version middleware.
- **Assert plan actions and concrete state + server values:**
  - Verify replacement vs in-place update explicitly in `ConfigPlanChecks.PreApply`:
    ```go
    ConfigPlanChecks: resource.ConfigPlanChecks{
        PreApply: []plancheck.PlanCheck{
            plancheck.ExpectResourceAction(resourceAddr, plancheck.ResourceActionReplace),
            // or plancheck.ResourceActionUpdate / plancheck.ResourceActionNoop
        },
    },
    ```
  - Assert exact state values and real server-side behavior (e.g. API state or auth checks), not merely an empty plan or `TestCheckResourceAttrSet`.
- **State check styles:** Existing tests predominantly use `Check: resource.ComposeTestCheckFunc(...)` (`TestCheckFunc`), which remains the standard pattern. `ConfigStateChecks` (`[]statecheck.StateCheck`) is also valid and especially useful for asserting explicit `null` values (such as `WriteOnly` attributes) or typed nested structures.
- **Anti-patterns to reject in review:**
  - **Allowlist-mirror tests:** Copying a production field list into a test and comparing the two slices proves nothing; verify exhaustiveness via reflection against the real struct, schema, or API model.
  - **Whitespace-brittle `ExpectError` regexes:** Terraform wraps diagnostic output across lines. Match stable error codes or short phrases joined with `\s+` (e.g. `regexp.MustCompile(`(?i)cannot\s+be\s+specified\s+when`)`) instead of rigid multi-word literal strings.

## Repo Test Helpers Quick Reference

| Package | Verified helpers to prefer |
|---|---|
| `internal/acctest` | `Providers`, `PreCheck`, `SkipIfNotAcceptanceTest`, `NamedTestCaseDirectory`, `PreCheckWithExplicitKibanaEndpoint`, `PreCheckWithWorkflowsEnabled` |
| `internal/acctest/checks` | `KibanaResourceDestroyCheck`, `KibanaResourceDestroyCheckCompositeID`, `TestCheckResourceAttrJSONSubset`, `CheckUserCanAuthenticate` |
| `internal/versionutils` | `CheckIfVersionIsUnsupported`, `CheckIfVersionIsSupported`, `CheckIfVersionMeetsConstraints`, `CheckIfNotServerless`, `SkipIfUnsupported`, `SkipIfUnsupportedConstraints`, `SkipIfUnsupportedAnyConstraints`, `FlavorAny`, `FlavorStateful`, `FlavorServerless` |

## Running Targeted Tests

```bash
# Unit tests
make test
go test -v ./internal/<pkg>/...

# Targeted acceptance tests (source .env first in a worktree)
TF_ACC=1 go test -v -run '^TestAcc<Name>$' ./internal/<pkg>/...

# Provider-defined actions require Terraform >= 1.14
TF_ACC=1 TF_ACC_TERRAFORM_VERSION=1.15.5 go test -v -run '^TestAccAction' ./internal/<pkg>/...
```

## Review Checklist

1. Are HCL fixtures in `testdata/<TestName>/<step>/` loaded via `acctest.NamedTestCaseDirectory` and `ConfigVariables` (no inline HCL)?
2. Are create, update, delete, import, cross-space (if applicable), and `unset -> empty -> set -> removed` lifecycles covered?
3. Do optional attribute additions include an `ExternalProviders` upgrade step with `plancheck.ExpectEmptyPlan()`?
4. Do API/response/consistency fixes have a live Stack acceptance test that actually runs in default CI?
5. Do unit tests exercise real `ModifyPlan` / `entitycore` entrypoints, and do acceptance steps assert `Replace` vs `Update` plus concrete state and server values?
6. Are `ExpectError` regexes resilient to wrapping (`\s+`) and free of allowlist-mirror tautologies?
