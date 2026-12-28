## ADDED Requirements

### Requirement: Factory output opens with a four-line restate

The `change-factory` PR body and `research-factory` comment SHALL open with four bold-labelled lines: `Problem`, `Belongs in` (`provider`, `API contract`, `application`, or `unproven`), `Change` (what will differ and what won't), and `Proof` (the test that fails now and passes after). The lines SHALL total 80 or fewer words including labels, SHALL NOT assert research readiness, and SHALL be followed by one collapsed `<details>` holding everything else.

#### Scenario: PR body leads with the restate
- **WHEN** `change-factory` opens a proposal PR
- **THEN** the body SHALL begin with the four lines and keep `Related to #<issue-number>` somewhere in the body

#### Scenario: Comment leads with the restate
- **WHEN** `research-factory` publishes its comment
- **THEN** the four lines SHALL be the first visible content after the invisible marker
