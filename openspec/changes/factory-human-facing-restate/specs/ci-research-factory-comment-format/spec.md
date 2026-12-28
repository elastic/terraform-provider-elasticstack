## MODIFIED Requirements

### Requirement: Comment opens with a provenance header
Immediately after the marker, the comment SHALL open with the restate from `ci-factory-human-facing-restate`, then one outer `<details>` containing a `## Implementation research` heading, a provenance header (run timestamp, workflow run link, and a notice that edits are read as input but not preserved verbatim), and all later subsections.

#### Scenario: Maintainer inspects an authored comment
- **WHEN** a maintainer reads a research comment produced by the workflow
- **THEN** the comment SHALL contain a `## Implementation research` heading
- **AND** the comment SHALL include a provenance line stating the timestamp and a link to the workflow run that produced it
- **AND** the comment SHALL include a notice stating that edits inside the comment are not preserved verbatim and that durable feedback should be provided via issue comments or edits to the issue body
- **AND** the comment SHALL open with the restate, and the `## Implementation research` heading SHALL sit inside the outer `<details>`
