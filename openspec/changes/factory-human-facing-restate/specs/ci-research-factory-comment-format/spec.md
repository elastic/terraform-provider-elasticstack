## ADDED Requirements

### Requirement: Comment leads with a human-facing restate before the provenance heading

The comment SHALL conform to the `ci-factory-human-facing-restate` capability. Immediately after the `<!-- gha-research-factory -->` marker and before the `## Implementation research` heading, the comment SHALL contain the four-line restate (`Problem` / `Belongs in` / `Change` / `Proof`). The marker itself renders invisibly and SHALL NOT count as content preceding the restate.

The `## Implementation research` heading and everything after it — the provenance header, all mandatory subsections defined elsewhere in this capability (`### Problem framing` through `### References`), and the existing pipeline-metadata `<details>` element — SHALL be enclosed inside one additional, outer `<details>` element placed immediately after the restate. Nesting the pipeline-metadata `<details>` inside this outer `<details>` is expected and SHALL NOT be treated as a violation of either requirement.

Moving this content behind the outer `<details>` element SHALL NOT be read as relaxing any other requirement in this capability about the content's structure, order, or the embedded JSON metadata: every other requirement continues to apply in full to the content now living inside the outer element.

#### Scenario: Maintainer sees the restate first on the issue timeline
- **WHEN** a maintainer views a research comment produced by the workflow without expanding anything
- **THEN** they SHALL see the four-line restate
- **AND** they SHALL NOT see the `## Implementation research` heading, the provenance header, or any mandatory subsection until they expand the outer `<details>` element

#### Scenario: Expanding the outer details reveals the full existing structure unchanged
- **WHEN** a maintainer expands the outer `<details>` element
- **THEN** they SHALL see the `## Implementation research` heading, the provenance header, and the mandatory subsections in the order already required elsewhere in this capability
- **AND** the pipeline-metadata `<details>` element SHALL still appear after `### References`, nested inside the outer element, independently collapsed

#### Scenario: Downstream metadata parsing is unaffected by the new wrapper
- **WHEN** a downstream consumer parses the comment body for the pipeline-metadata JSON fence
- **THEN** it SHALL still find exactly one such fence inside exactly one "🤖 Pipeline metadata" `<details>` element, regardless of that element now being nested inside the new outer `<details>` element

#### Scenario: Restate's Belongs in line reflects the research's own framing
- **WHEN** the agent has completed its `### Problem framing` and `### Recommendation` sections
- **THEN** the restate's `Belongs in` line SHALL be consistent with that framing, using `unproven` when the research itself concludes with an open question about where the change belongs
