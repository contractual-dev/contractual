// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
)

type oracleScenario struct {
	Scenario string       `json:"scenario"`
	Calls    []oracleCall `json:"calls"`
}

type oracleCall struct {
	Call   string            `json:"call"`
	Args   []json.RawMessage `json:"args"`
	Result json.RawMessage   `json:"result"`
}

func TestDifferScenarios(t *testing.T) {
	testScenarios(t, "differ.json")
}

func TestStructuralScenarios(t *testing.T) {
	testScenarios(t, "structural.json")
}

func TestPatternScenarios(t *testing.T) {
	testScenarios(t, "patterns.json")
}

func TestOptionalPropertyCompatibilityScenarios(t *testing.T) {
	testScenarios(t, "optional-property-compatibility.json")
}

func testScenarios(t *testing.T, file string) {
	t.Helper()
	var cases []oracleScenario
	readCases(t, file, &cases)
	for _, scenario := range cases {
		t.Run(scenario.Scenario, func(t *testing.T) {
			var previousWalk []types.RawChange
			for _, call := range scenario.Calls {
				args := make([]any, len(call.Args))
				for i, argument := range call.Args {
					args[i] = parse(t, argument)
				}
				var actual any
				switch call.Call {
				case "diffOpenApiObjects":
					actual = DiffOpenAPIObjects(mustObject(t, args[0]), mustObject(t, args[1]))
				case "diffStructural":
					actual = DiffStructural(mustObject(t, args[0]), mustObject(t, args[1]))
				case "walk":
					previousWalk = core.Walk(args[0], args[1])
					actual = previousWalk
				case "assembleResult":
					actual = core.AssembleResult(previousWalk, args[0])
				case "deepEqual":
					actual = core.DeepEqual(args[0], args[1])
				default:
					t.Fatalf("unexpected oracle call %q", call.Call)
				}
				assertJSON(t, call.Call, actual, call.Result)
			}
		})
	}
}

func readCases(t *testing.T, file string, target any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func parse(t *testing.T, data []byte) any {
	t.Helper()
	value, err := core.ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func mustObject(t *testing.T, value any) *core.Object {
	t.Helper()
	obj, ok := core.AsObject(value)
	if !ok {
		t.Fatalf("expected a JSON object, got %T", value)
	}
	return obj
}

// Compare the entire wire result, including absent versus null values,
// ordered changes, contexts, categories, message text and bump recommendation.
func assertJSON(t *testing.T, call string, actual any, expected []byte) {
	t.Helper()
	data, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	if !core.DeepEqual(parse(t, data), parse(t, expected)) {
		t.Fatalf("%s\nwant: %s\ngot:  %s", call, expected, data)
	}
}
