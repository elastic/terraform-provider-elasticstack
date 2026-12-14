## 1. Remove the stale `//nolint:modernize` directive

- [ ] 1.1 In `internal/clients/kibanaoapi/streams.go:69`, delete the trailing `//nolint:modernize`
      comment from the `Settings` field of `StreamIngestSettings`, leaving the field declaration
      (`Settings StreamIngestSettings \`json:"settings,omitempty"\``) and every other line in the
      file unchanged.
- [ ] 1.2 Do not touch any other `//nolint` directive in the repository, including the three other
      `//nolint:modernize` directives identified in `design.md`
      (`internal/kibana/alerting_v2/rule/artifact_data_type.go:74`,
      `internal/kibana/agentbuilderagent/access_control_unit_test.go:48`,
      `internal/utils/typeutils/tfsdk_reflect_test.go:54`) — they are confirmed live and out of
      scope.
- [ ] 1.3 Do not modify `.golangci.yaml` or any workflow file.

## 2. Validate

- [ ] 2.1 Run `OPENSPEC_TELEMETRY=0 ./node_modules/.bin/openspec validate streams-remove-stale-nolint --type change`
      and resolve any reported issues.
- [ ] 2.2 At implementation time (not in this proposal), run `make check-lint` (or
      `golangci-lint run ./internal/clients/kibanaoapi/...`) locally and confirm the
      `nolintlint`/`modernize` finding at `streams.go:69` no longer appears, and that no new lint
      finding is introduced on the now-uncommented line.
- [ ] 2.3 At implementation time, confirm the `lint` job in the resulting pull request's CI run
      passes `make check-lint`.
