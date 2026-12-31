## Why

`elasticstack_fleet_output` fails every apply on a Kafka output whose `auth_type` is not `"none"` but which carries a `connection_type` saved outside Terraform:

```
Error: Provider produced inconsistent result after apply
...produced an unexpected new value: .kafka: inconsistent values for sensitive attribute.
```

The Fleet UI sends `connection_type` (for example `"plaintext"`) on every save, whatever the auth type. Fleet keeps the stored value on an update that omits it; its update path clears `connection_type` only when the output type changes. The resource copied the value into state. Configuration cannot set it (the schema allows `connection_type` only with `auth_type = "none"`), so every plan removed it, the update omitted it, Fleet returned it again, and the result contradicted the plan. The error names the whole `kafka` object because it contains the sensitive `password`.

Fleet uses `connection_type` only for `auth_type = "none"`; the compiled agent policy does not contain it.

## What Changes

- When the Fleet response has an `auth_type` other than `"none"`, read `kafka.connection_type` as null, whatever the response contains. With `auth_type = "none"` it is read from the response as before.
- Import follows the same rule.

Not breaking: no schema change. Configurations cannot set `connection_type` with another auth type, so no configured value is affected. Outputs that previously failed now apply.

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `fleet-output`: REQ-012 also defines how `kafka.connection_type` is read for auth types other than `"none"`.
