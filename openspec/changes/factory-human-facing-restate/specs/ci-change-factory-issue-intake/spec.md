## ADDED Requirements

### Requirement: Proposal pull request body leads with a human-facing restate

The proposal pull request body the agent creates via `create-pull-request` SHALL conform to the `ci-factory-human-facing-restate` capability: it SHALL open with the four-line restate (`Problem` / `Belongs in` / `Change` / `Proof`), before any other content, and SHALL enclose the remainder of the body — including the proposal summary, the test plan, and the required `Related to #<issue-number>` phrase — inside one trailing `<details>` element placed immediately after the restate.

The `Related to #<issue-number>` phrase SHALL remain present verbatim somewhere in the body text, regardless of whether it is inside the trailing `<details>` element; duplicate-pull-request detection scans the full raw body text and is unaffected by the element's default-collapsed rendering.

#### Scenario: Maintainer sees the restate before expanding the PR body
- **WHEN** the `change-factory` agent opens the proposal pull request for an issue
- **THEN** the pull request body SHALL begin with the four-line restate
- **AND** the proposal summary and test plan SHALL be enclosed in a single trailing `<details>` element that is collapsed by default

#### Scenario: Duplicate-PR detection still finds the linkage phrase
- **WHEN** a later `change-factory` run checks for an existing linked pull request on the same issue
- **THEN** it SHALL still find the literal `Related to #<issue-number>` phrase in the pull request body text, whether that phrase sits inside the trailing `<details>` element or not

#### Scenario: Restate reflects the agent's actual scope decision
- **WHEN** the agent has determined the proposal's capability scope and whether `human_direction` or a research comment governed it
- **THEN** the restate's `Belongs in` line SHALL reflect that determination (`provider`, `API contract`, `application`, or `unproven`), consistent with the scope the resulting OpenSpec change artifacts actually describe
