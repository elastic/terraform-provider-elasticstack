Creates and manages Kibana [Alerting v2 rules](https://www.elastic.co/docs/api/doc/kibana/group/endpoint-alerting-v2): ES|QL rules that create alerts (`kind = "alert"`) or only store matching events (`kind = "signal"`).

**Prerequisites.** The target Elastic Stack must be version 9.6.0 or later and the Alerting v2 engine must be enabled in the target space through the `alerting:v2:enabled` Kibana advanced setting. Requests against a space where the engine is disabled fail with a diagnostic naming that setting.

**Update semantics.** Create and update both issue a single `PUT` whose body is built entirely from the configuration, so every apply is a full replacement of the rule's configuration (last write wins): attributes removed from the configuration are removed server-side, and edits made in the Kibana UI between a refresh and an apply are overwritten. `kind` is immutable server-side, so changing it forces a new resource: Terraform destroys the rule and creates a new one.

**Lifecycle configuration.** An alert rule evaluates `query.base` on every `schedule.every`, with `query.breach.segment` deciding which rows breach, `recovery` deciding when an alert recovers, `no_data` deciding what happens to a group that stops returning rows, `state_transition` delaying the `pending` and `recovering` phases, `grouping` choosing the fields that identify an alert group, and `artifacts` attaching runbooks and dashboards. `metadata.routing_tags` link the rule's alerts to Alerting v2 action policies: a policy applies when its `matcher.tags` contains at least one of the rule's routing tags.

**Managed scope.** Terraform-managed rules are ES|QL rules. The resource does not expose `metadata.builder` (the Kibana UI form that authored a rule), the rule actors, or runtime state. Importing a rule that was built in the Kibana UI emits a warning on every refresh until the first write, which converts it to an ES|QL rule by clearing the builder.

**String lengths.** Length limits count UTF-16 code units, as Kibana does, so a character outside the Basic Multilingual Plane (most emoji) counts as two.
