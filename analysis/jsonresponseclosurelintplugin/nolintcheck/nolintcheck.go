// Package nolintcheck is a fixture for verifying that a targeted nolint
// directive for jsonresponseclosurelint works in the custom golangci-lint binary.
// See golangci.yaml in this directory for how it is run.
package nolintcheck

type item struct{ name string }

type body struct{ item item }

type response struct{ JSON200 *body }

func flagged(resp *response) func() *item {
	return func() *item {
		return &resp.JSON200.item // reported
	}
}

func suppressed(resp *response) func() *item {
	return func() *item {
		return &resp.JSON200.item //nolint:jsonresponseclosurelint // fixture: proves targeted suppression works
	}
}
