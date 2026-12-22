## 1. Fix

- [x] 1.1 Read `kafka.connection_type` as null when the response's `auth_type` is not `"none"`

## 2. Tests

- [x] 2.1 Unit test: `connection_type` is null for `user_pass` and `ssl` responses that contain one, read for `none`
- [x] 2.2 Acceptance test (9.5+, the first version whose API accepts it with `user_pass`): `connection_type` set through the Fleet API on a `user_pass` output; the next apply changes the username without an inconsistent result and a follow-up plan is empty

## 3. Validation

- [x] 3.1 Unit tests, `go vet` and `golangci-lint` on `internal/fleet/output`
- [x] 3.2 `openspec validate --strict`
- [ ] 3.3 Acceptance tests against a stack with a Fleet Server (CI)
