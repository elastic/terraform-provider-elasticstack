# Upstream

This skill is a vendored copy of `plugins/terraform/skills/provider-test-patterns/` from
[hashicorp/agent-skills](https://github.com/hashicorp/agent-skills).

- Source: https://github.com/hashicorp/agent-skills/tree/5e30fa5c867ba6777c37e4206babfd08049c396f/plugins/terraform/skills/provider-test-patterns
- Pinned commit: `5e30fa5c867ba6777c37e4206babfd08049c396f`
- License: MPL-2.0 ([upstream LICENSE](https://github.com/hashicorp/agent-skills/blob/5e30fa5c867ba6777c37e4206babfd08049c396f/LICENSE)). This directory is not covered by the Apache-2.0 license of this repository.
- Copied unmodified: `SKILL.md` and `references/` are byte-identical to upstream at the pinned commit. Only this file was added.

## Repo precedence

This repository's `CLAUDE.md` and `dev-docs/high-level/coding-standards.md` take precedence over this skill wherever they disagree. The skill's generic examples differ from this repository in these ways (see `coding-standards.md`):

- Resource layout: follow the `system_user` package layout (`resource.go`, `schema.go`, `create.go`, `read.go`, `update.go`, `delete.go`, `models.go`) rather than a single file.
- Acceptance tests live in `acc_test.go`, not `<name>_resource_test.go`.
- Test Terraform lives in `testdata/<test_name>/<step_description>/` and is loaded with `ConfigDirectory: acctest.NamedTestCaseDirectory(...)` plus `ConfigVariables`, not inline `fmt.Sprintf` configs.
- The final state is derived from a read after each create or update, not from the mutating call's response.
- Use the Plugin Framework only, and prefer the repository's existing helpers (`typeutils`, `diagutil`, `customtypes`) over the skill's generic code.

## Known upstream issues

- `references/checks.md`, "No-Op After Update Example": the third step reverts the configuration from `updated` to `basic` but sets `ExpectEmptyPlan()` in `PreApply`. A correct provider must plan an update before applying the revert, so that check is wrong there; the empty-plan check belongs after the revert is applied or in a fourth step that repeats the unchanged configuration. This file is not edited here; agents and reviewers must not copy that expectation, and the repo-wins rule in the adversarial review prompt applies.

## Updating

Do not edit the upstream files in place. To update, review the upstream diff between the pinned commit and a newer one, re-copy `SKILL.md` and `references/` from that commit, and change the pinned commit above. See "Updating the vendored HashiCorp skills" in `dev-docs/high-level/code-review.md`.
