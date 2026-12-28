## 1. Author the workflow trigger and deterministic pre-fetch

- [ ] 1.1 Add the authored GitHub Agentic Workflow source (`.github/workflows/adversarial-review.md`
      or similar) using `pull_request_target`/`types: [labeled]` for a dedicated label (e.g.
      `adversarial-review`), with a deterministic `verify_label` step and deterministic trigger-label
      removal, modeled on `.github/workflows/openspec-verify-label.md` but fully independent of the
      `verify-openspec` label (REQ-002).
- [ ] 1.2 Add the deterministic pre-fetch step that writes the PR diff, changed-file list, and CI
      check-run conclusions for the head commit, explicitly excluding `openspec/` file content from
      that staged context (REQ-003).
- [ ] 1.3 Compile the workflow with `gh aw compile` and commit the generated `.lock.yml` alongside the
      source (REQ-001).

## 2. Implement the adversarial review prompt

- [ ] 2.1 Write the agent prompt enforcing the two-phase procedure: draft all five findings categories
      and a verdict from the diff/source/CI data only, then optionally read `openspec/` afterward with
      mandatory disclosure in the posted comment if that happens (REQ-004).
- [ ] 2.2 Specify the regression-test check requiring both a cited new/modified test and a cited
      passing relevant CI check, with CRITICAL findings for either gap (REQ-005).
- [ ] 2.3 Specify the idiomatic-Go, idiomatic-provider, and idiomatic-to-this-repo checks, each
      requiring a file/line and a concrete failure, and the idiomatic-to-this-repo check additionally
      requiring a cited closest-precedent file in this repository (REQ-006).
- [ ] 2.4 Specify the provider-bug/application-bug/unproven classification for bug findings, requiring
      cited evidence or an explicit `unproven` label (REQ-007).

## 3. Implement comment-only output and guardrails

- [ ] 3.1 Add a marker-based sticky `add-comment` safe output (create-or-update, max 1 per run)
      stating "would approve" / "would not approve" plus the findings (REQ-008).
- [ ] 3.2 Configure safe outputs so the workflow declares no `submit-pull-request-review` and no
      `push-to-pull-request-branch`, and does not invoke `openspec archive` (REQ-009).
- [ ] 3.3 Confirm the new label and workflow do not read, set, or remove the `verify-openspec` label
      and do not depend on `verify-openspec`'s run or outcome (REQ-002).

## 4. Document and validate

- [ ] 4.1 Update `dev-docs/high-level/code-review.md` (or add an adjacent section) describing the new
      label, what it checks, and that v1 never approves or archives.
- [ ] 4.2 Run `OPENSPEC_TELEMETRY=0 openspec validate adversarial-review-agent --type change` and
      resolve any reported issues.
