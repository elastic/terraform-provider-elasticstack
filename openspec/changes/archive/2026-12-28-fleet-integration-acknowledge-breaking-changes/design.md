## Context

`writeIntegration` backs both create and update and builds `fleet.InstallPackageOptions`. `allow_outdated_version` is the closest precedent.

## Decisions

### Decision 1 — Explicit opt-in, not implied by `force`

Fleet deliberately keeps this check separate from `force`. Many configurations set `force = true` permanently, so implying the acknowledgement would silently remove the safeguard for them.

### Decision 2 — Send only when known, gate at 9.5.7

Kibana's API docs say the field is available since 9.5.0, but it first shipped in 9.5.7 (elastic/kibana#301973). Kibana 9.5.6 rejects it with HTTP 400 as an unknown property. Older servers therefore reject the key, so the key is omitted when unset, and any explicit value, including `false`, is gated.

### Decision 3 — No read-path change

The API does not return the field. Read leaves it as configured, like `force`.

### Decision 4 — Skip the install when nothing it depends on changed

Removing the attribute after an upgrade plans an in-place update. Fleet only checks the acknowledgement when the version changes, so re-installing the same version would do nothing useful. Update skips the install when `version`, `space_id`, `kibana_connection`, and the other install options match prior state. This also covers updates that only change `skip_destroy` or `timeouts`.

## Risks / Trade-offs

- A configuration that leaves the attribute at `true` acknowledges every later breaking upgrade too. Users who want a prompt for each one should remove it after upgrading.

- When `space_id` is unset, a version change replaces the resource, so Fleet sees an uninstall and a fresh install rather than an upgrade and never runs the check. This behavior predates this change. The acceptance test sets `space_id` to exercise a real upgrade.

## Non-Goals

- Changing how an unset `space_id` is planned.
- The `elasticstack_fleet_custom_integration` resource and the bulk install and policy upgrade endpoints.
