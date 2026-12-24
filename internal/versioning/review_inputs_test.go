// SPDX-License-Identifier: Apache-2.0

package versioning

import (
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/differs/openapi"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/packages/types"
)

const (
	payments = "payments-api"
	orders   = "orders-api"
	baseline = `openapi: 3.1.0
info: {title: Acme, version: 2.4.0}
paths:
  /payments:
    post:
      requestBody:
        content:
          application/json:
            schema: {type: object, additionalProperties: false, properties: {}}
      responses: {"200": {description: ok}}
`
	legacy = `  /legacy-payments:
    get: {responses: {"200": {description: ok}}}
`
	refunds = `  /refunds:
    get: {responses: {"200": {description: ok}}}
`
	receipt = `  /receipt:
    get: {responses: {"200": {description: ok}}}
`
)

var optionalField = strings.Replace(baseline, "properties: {}", "properties: {memo: {type: string}}", 1)

func compare(t *testing.T, from, to string) types.DiffResult {
	t.Helper()
	parse := func(source string) *core.Object {
		data, err := bundle.Parse([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		return data.(*core.Object)
	}
	return openapi.DiffOpenAPIObjects(parse(from), parse(to))
}

func intent(t *testing.T, file, contract, bump, body string) types.ChangesetFile {
	t.Helper()
	parsed, err := changesets.ParseChangeset("---\n" + contract + ": " + bump + "\n---\n" + body)
	if err != nil {
		t.Fatal(err)
	}
	return types.ChangesetFile{Filename: file, Bumps: parsed.Bumps, Body: parsed.Body}
}

// I2, G6, review-coverage.feature. Pin the structural inputs separately from
// the PR gate. A clean cumulative comparison cannot supply the PR result.
func TestReviewComparisonPairs(t *testing.T) {
	for _, tc := range []struct {
		name, approved, base, head string
		pr, total                  types.SuggestedBump
	}{
		{"compatible PR after a break", baseline + legacy, baseline, optionalField, "minor", "major"},
		{"remove unreleased route", baseline, baseline + refunds, baseline, "major", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pr, total := compare(t, tc.base, tc.head), compare(t, tc.approved, tc.head)
			if pr.SuggestedBump != tc.pr || total.SuggestedBump != tc.total || pr.Summary.Unknown != 0 || total.Summary.Unknown != 0 {
				t.Fatalf("PR and cumulative classifications = %+v / %+v", pr, total)
			}
		})
	}
}

// I2, C11–C13, review-coverage.feature. These checks exercise the existing
// parser, aggregation and version arithmetic independently of plan admission.
func TestHighestRequestedVersion(t *testing.T) {
	for _, tc := range []struct{ name, first, second, channel, want string }{
		{"patch and minor", "patch", "minor", "", "2.5.0"},
		{"minor and major", "minor", "major", "", "3.0.0"},
		{"major before patch in beta", "major", "patch", "beta", "3.0.0-beta.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := []types.ChangesetFile{intent(t, "one.md", payments, tc.first, "First"), intent(t, "two.md", payments, tc.second, "Second")}
			requested := changesets.AggregateBumps(entries)
			got, err := changesets.IncrementVersionWithPreRelease("2.4.0", requested[payments], tc.channel)
			if err != nil || got != tc.want {
				t.Fatalf("next = %s, want %s, error %v", got, tc.want, err)
			}
		})
	}
}
