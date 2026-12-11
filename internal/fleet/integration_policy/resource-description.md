Creates or updates a Fleet Integration Policy.

The [Kibana Fleet UI](https://www.elastic.co/guide/en/fleet/current/add-integration-to-policy.html)
can be used as a reference for what data needs to be provided. Instead of saving
a new integration configuration, the API request can be previewed, showing what
values need to be provided for inputs and their streams.

Some Kibana features store data in an integration policy's input- or
stream-level `config`, for example the packs that Osquery assigns to an agent
policy. This data is not managed by this resource, and the Fleet API that the
resource updates the policy with drops it. The resource preserves it: it reads
the `config` before each update and writes back whatever the update removed.
Kibana's APM plugin also stores API keys there, which APM Server uses to read
source maps and agent configuration. Kibana restores those keys itself in
8.19.18, 9.3.7 and 9.4.4 and later patch releases of those minor versions, and
in 9.5.0 and later; on other versions the resource preserves them.

Preserving `config` has a cost. When an update removed `config`, the resource
writes the policy twice, so the update creates two package policy revisions and
two agent policy revisions. Agents can briefly receive the first revision,
without the `config` (for example without the Osquery packs), before they
receive the second. If another client modifies the policy while the resource is
updating it, the resource still writes back the `config` it read before the
update and reports a warning, so `config` that the other client removed in the
meantime, such as an Osquery pack, can come back.

This is a workaround until Fleet keeps `config` when it updates a policy
([elastic/kibana#310037](https://github.com/elastic/kibana/issues/310037)).
Removing it is tracked in
[issue #5570](https://github.com/elastic/terraform-provider-elasticstack/issues/5570).
