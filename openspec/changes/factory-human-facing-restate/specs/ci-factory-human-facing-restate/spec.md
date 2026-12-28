## ADDED Requirements

### Requirement: Human-facing output opens with a four-line restate

Any factory agent capability that adopts this capability SHALL make its primary durable human-facing output (a pull request body, or an issue comment) open with exactly four lines, in this order, each starting with a bold label:

1. `**Problem:**` — what's wrong or missing, and for whom.
2. `**Belongs in:**` — one of `provider`, `API contract`, `application`, `unproven` (see the enum requirement below).
3. `**Change:**` — what will differ, and what won't.
4. `**Proof:**` — the test that fails now and passes after.

These four lines SHALL be the first visible content of the output. Any content that is produced before them by mechanisms outside the agent's own text (for example, a workflow-prepended HTML-comment marker) does not count as preceding content, because such markers render invisibly.

#### Scenario: Restate opens a pull request body
- **WHEN** an agent capability that adopts this requirement creates a pull request
- **THEN** the pull request body SHALL begin with the four labelled lines, in the fixed order `Problem`, `Belongs in`, `Change`, `Proof`
- **AND** no other prose, heading, or content SHALL appear before them

#### Scenario: Restate opens a sticky comment after an invisible marker
- **WHEN** an agent capability that adopts this requirement creates or updates an issue comment, and the workflow prepends an HTML-comment marker to the comment body before publishing
- **THEN** the four labelled lines SHALL be the first content a reader sees when the comment renders
- **AND** the invisible marker preceding them in the raw text SHALL NOT be treated as a violation of "shown first"

### Requirement: Restate stays within an 80-word combined budget

The combined word count across all four restate lines (`Problem` + `Belongs in` + `Change` + `Proof`, counting whitespace-delimited tokens including the bold labels themselves) SHALL be 80 words or fewer. The budget applies to the four lines together, not to each line individually.

#### Scenario: Restate within budget
- **WHEN** an agent drafts a restate whose four lines total 80 words or fewer
- **THEN** the restate SHALL be emitted as drafted

#### Scenario: Restate exceeds budget
- **WHEN** an agent drafts a restate whose four lines total more than 80 words
- **THEN** the agent SHALL shorten the lines (moving any content that doesn't fit into the trailing `<details>` element) before emitting the output, rather than emitting an over-budget restate

### Requirement: `Belongs in` uses one of four fixed values

The `Belongs in` line SHALL contain exactly one of the following values, with this meaning:

- `provider`: the change is in this Terraform provider's own code, schema, or behavior.
- `API contract`: the change concerns the upstream Elasticsearch or Kibana API's documented behavior or contract, not the provider's own code.
- `application`: the change concerns how a user's Terraform configuration or downstream application consumes the provider, rather than the provider or the upstream API.
- `unproven`: the agent cannot yet confirm which of the above applies — for example, because the issue's scope is still ambiguous, or because research has not yet established where the behavior lives.

#### Scenario: Agent selects a value from the enum
- **WHEN** an agent emits the restate's `Belongs in` line
- **THEN** the value SHALL be exactly one of `provider`, `API contract`, `application`, or `unproven`

#### Scenario: Unconfirmed placement is marked unproven rather than guessed
- **WHEN** an agent cannot confirm, from the issue and any available research, whether a requested change belongs in the provider, the API contract, or the application layer
- **THEN** the agent SHALL use `unproven` rather than selecting one of the other three values speculatively

### Requirement: Everything beyond the restate is collapsed inside one trailing `<details>` element

Immediately after the four-line restate, the output SHALL contain exactly one HTML `<details>` element that encloses all remaining content the agent would otherwise have shown inline. The `<details>` element SHALL be closed by default (no `open` attribute) so a reader sees only the restate without interacting with the output.

This requirement governs *placement*, not *content*: any other capability's requirements about what the remaining content must contain (required sections, required literal phrases, embedded machine-readable blocks, etc.) continue to apply in full to the content now living inside the `<details>` element. Moving that content behind a collapsed element SHALL NOT be read as removing, relaxing, or hiding it from automated or text-based inspection — only from a human reader who has not expanded it.

#### Scenario: Reader sees only the restate by default
- **WHEN** a maintainer views a pull request or comment produced under this capability on GitHub without interacting with it
- **THEN** they SHALL see the four-line restate and a collapsed disclosure control
- **AND** they SHALL NOT see the detailed content until they expand it

#### Scenario: Automated text scanning still finds content inside the collapsed element
- **WHEN** a deterministic process (for example, duplicate-PR detection scanning for a literal phrase, or a parser extracting an embedded JSON block) inspects the raw body or comment text
- **THEN** it SHALL find that content exactly as it would if the `<details>` wrapper were not present, because the wrapper only affects default visual rendering, not the underlying text

### Requirement: Restate compliance is prompt-level guidance, not deterministically enforced

No CI step, lint rule, or deterministic workflow script SHALL be added to validate the restate's presence, line order, word count, or `Belongs in` value. Compliance SHALL rely entirely on the consuming agent's prompt instructions.

#### Scenario: Maintainer inspects the workflow for new validation
- **WHEN** a maintainer inspects a workflow that adopts this capability after this capability is implemented
- **THEN** they SHALL find no new deterministic step, script, or CI check whose purpose is validating the restate
- **AND** the only mechanism producing the restate SHALL be instructions inside the agent's prompt text
