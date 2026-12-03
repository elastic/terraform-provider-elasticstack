Creates and manages a Kibana [Alerting v2 action policy](https://www.elastic.co/docs/api/doc/kibana/group/endpoint-alerting-v2): it selects alerts produced by Alerting v2 rules and dispatches notifications for them to destinations such as workflows.

**Prerequisites.** The target Elastic Stack must be version 9.7.0 or later and the Alerting v2 engine must be enabled in the target space through the `alerting:v2:enabled` Kibana advanced setting. Requests against a space where the engine is disabled fail with a diagnostic naming that setting.

**Update semantics.** Create and update both issue a single `PUT` whose body is built entirely from the configuration, so every apply is a full replacement of the policy's configuration (last write wins): attributes removed from the configuration are removed server-side, and edits made in the Kibana UI between a refresh and an apply are overwritten. `enabled` is always sent, so a policy is created in, or replaced into, the configured state in one request.

**Managed scope.** Snooze state (`snoozed_until`), the policy's API key, and the actors that created or last updated it are runtime state and are not exposed. Snoozing a policy in Kibana does not cause drift.
