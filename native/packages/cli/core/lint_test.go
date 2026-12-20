// SPDX-License-Identifier: Apache-2.0

package core

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/types"
)

func TestLintContracts(t *testing.T) {
	specPath, err := filepath.Abs("../../../../tests/fixtures/json-schema/order-base.json")
	if err != nil {
		t.Fatal(err)
	}

	contracts := []types.ResolvedContract{
		{
			ContractDefinition: types.ContractDefinition{
				Name: "disabled", Type: types.ContractTypeAsyncAPI,
				Lint: types.Some(types.DisabledOverride()),
			},
			AbsolutePath: specPath,
		},
		{
			ContractDefinition: types.ContractDefinition{
				Name: "unavailable", Type: types.ContractTypeAsyncAPI,
			},
			AbsolutePath: specPath,
		},
		{
			ContractDefinition: types.ContractDefinition{
				Name: "custom", Type: types.ContractTypeAsyncAPI,
				Lint: types.Some(types.StringOverride(`echo warning: "{spec}"`)),
			},
			AbsolutePath: specPath,
		},
	}

	var statuses []LintStatus
	results := LintContractsWithProgress(contracts, func(_ types.ResolvedContract, status LintStatus) {
		statuses = append(statuses, status)
	})
	if want := []LintStatus{LintDisabled, LintUnavailable, LintRunning}; !reflect.DeepEqual(statuses, want) {
		t.Fatalf("statuses = %v, want %v", statuses, want)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}

	unavailable := results[0]
	if unavailable.Contract != "unavailable" || unavailable.SpecPath != specPath || len(unavailable.Errors) != 1 || len(unavailable.Warnings) != 0 {
		t.Errorf("unexpected unavailable linter result: %+v", unavailable)
	}
	if len(unavailable.Errors) == 1 && unavailable.Errors[0].Message != "No linter available for asyncapi. Configure a custom lint command or set lint: false." {
		t.Errorf("unexpected unavailable linter message: %s", unavailable.Errors[0].Message)
	}
	custom := results[1]
	if custom.Contract != "custom" || len(custom.Errors) != 0 || len(custom.Warnings) != 1 {
		t.Errorf("unexpected custom linter result: %+v", custom)
	}
	if withoutProgress := LintContracts(contracts); !reflect.DeepEqual(results, withoutProgress) {
		t.Errorf("LintContracts results differ from LintContractsWithProgress: %+v", withoutProgress)
	}
}
