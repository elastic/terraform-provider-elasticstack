## 1. Remove the stale `//nolint:modernize` directive

- [x] 1.1 In `internal/clients/kibanaoapi/streams.go:69`, delete the trailing `//nolint:modernize`
      comment from the `Settings` field of `StreamIngestSettings` **and** drop `omitempty` from its
      JSON tag (`json:"settings"`), leaving every other line in the file unchanged. Deleting only the
      comment is not enough: on `golang.org/x/tools` v0.53.0 (current `main`) `modernize` then reports
      `omitzero: Omitempty has no effect on nested struct fields`. `omitempty` is a no-op on a struct
      field, so the marshaled JSON does not change.
- [x] 1.2 Do not touch any other `//nolint` directive in the repository, including the three other
      `//nolint:modernize` directives identified in `design.md`
      (`internal/kibana/alerting_v2/rule/artifact_data_type.go:74`,
      `internal/kibana/agentbuilderagent/access_control_unit_test.go:48`,
      `internal/utils/typeutils/tfsdk_reflect_test.go:54`) — they are confirmed live and out of
      scope.
- [x] 1.3 Do not modify `.golangci.yaml` or any workflow file.

## 2. Validate

- [x] 2.1 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate streams-remove-stale-nolint --type change`
      and resolve any reported issues.
- [x] 2.2 At implementation time (not in this proposal), run `make check-lint` (or
      `golangci-lint run ./internal/clients/kibanaoapi/...`) locally and confirm the
      `nolintlint`/`modernize` finding at `streams.go:69` no longer appears, and that no new lint
      finding is introduced on the now-uncommented line.
- [x] 2.3 At implementation time, confirm the `lint` job in the resulting pull request's CI run
      passes `make check-lint`.
