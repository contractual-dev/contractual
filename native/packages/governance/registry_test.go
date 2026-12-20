// SPDX-License-Identifier: Apache-2.0

package governance

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/types"
)

func TestRegistry(t *testing.T) {
	// Isolate registry state so this test can also run once native engines are
	// registered at startup.
	clearRegistry(t, &linters)
	clearRegistry(t, &differs)

	defaultOverride := types.Optional[types.ToolOverride]{}
	disabled := types.Some(types.DisabledOverride())
	named := func(name string) types.Optional[types.ToolOverride] {
		return types.Some(types.StringOverride(name))
	}

	if GetLinter(types.ContractTypeOpenAPI, defaultOverride) != nil ||
		GetDiffer(types.ContractTypeOpenAPI, defaultOverride) != nil ||
		HasLinter(types.ContractTypeOpenAPI) || HasDiffer(types.ContractTypeOpenAPI) {
		t.Fatal("unregistered engines should be absent")
	}
	assertJSON(t, GetRegisteredLinterTypes(), "[]")
	assertJSON(t, GetRegisteredDifferTypes(), "[]")

	lintEngine := func(name string) types.LintFn {
		return func(path string, options types.LintOptions) (types.LintResult, error) {
			return types.LintResult{Contract: name, SpecPath: path}, nil
		}
	}
	diffEngine := func(name string) types.DiffFn {
		return func(oldPath, newPath string, options types.DiffOptions) (types.DiffResult, error) {
			return types.DiffResult{Contract: name}, nil
		}
	}

	RegisterLinter(types.ContractTypeJSONSchema, lintEngine("schema"))
	RegisterDiffer(types.ContractTypeJSONSchema, diffEngine("schema"))
	if GetLinter(types.ContractTypeJSONSchema, named("redocly")) == nil ||
		GetDiffer(types.ContractTypeJSONSchema, named("oasdiff")) == nil {
		t.Fatal("unregistered alias should fall back to the contract default")
	}

	RegisterLinter(types.ContractTypeOpenAPI, lintEngine("openapi"))
	RegisterDiffer(types.ContractTypeOpenAPI, diffEngine("openapi"))
	RegisterLinter(types.ContractTypeJSONSchema, lintEngine("schema replacement"))
	RegisterDiffer(types.ContractTypeJSONSchema, diffEngine("schema replacement"))

	wantOrder := []types.ContractType{types.ContractTypeJSONSchema, types.ContractTypeOpenAPI}
	for _, got := range [][]types.ContractType{GetRegisteredLinterTypes(), GetRegisteredDifferTypes()} {
		if !reflect.DeepEqual(got, wantOrder) {
			t.Fatalf("registration order: got %v, want %v", got, wantOrder)
		}
		got[0] = types.ContractTypeODCS
	}
	if !reflect.DeepEqual(GetRegisteredLinterTypes(), wantOrder) ||
		!reflect.DeepEqual(GetRegisteredDifferTypes(), wantOrder) {
		t.Fatal("returned type slices must be independent of the registry")
	}

	if !HasLinter(types.ContractTypeOpenAPI) || !HasDiffer(types.ContractTypeOpenAPI) {
		t.Fatal("registered engines should be present")
	}
	if GetLinter(types.ContractTypeOpenAPI, disabled) != nil || GetDiffer(types.ContractTypeOpenAPI, disabled) != nil {
		t.Fatal("false must disable registered engines")
	}

	for _, name := range []string{"openapi", "redocly", "OPENAPI-REDOCLY", "Spectral"} {
		linter := GetLinter(types.ContractTypeJSONSchema, named(name))
		if linter == nil {
			t.Fatalf("missing linter alias %q", name)
		}
		result, err := linter("spec.yaml", nil)
		if err != nil || result.Contract != "openapi" || result.SpecPath != "spec.yaml" {
			t.Fatalf("linter alias %q resolved incorrectly: %+v, %v", name, result, err)
		}
	}
	for _, name := range []string{"json-schema", "AJV", "json-schema-ajv"} {
		linter := GetLinter(types.ContractTypeOpenAPI, named(name))
		if linter == nil {
			t.Fatalf("missing linter alias %q", name)
		}
		result, err := linter("schema.json", nil)
		if err != nil || result.Contract != "schema replacement" {
			t.Fatalf("linter alias %q resolved incorrectly: %+v, %v", name, result, err)
		}
	}
	for _, name := range []string{"openapi", "OASDIFF", "openapi-oasdiff"} {
		differ := GetDiffer(types.ContractTypeJSONSchema, named(name))
		if differ == nil {
			t.Fatalf("missing differ alias %q", name)
		}
		result, err := differ("old.yaml", "new.yaml", nil)
		if err != nil || result.Contract != "openapi" {
			t.Fatalf("differ alias %q resolved incorrectly: %+v, %v", name, result, err)
		}
	}
	for _, name := range []string{"json-schema", "JSON-SCHEMA-DIFFER"} {
		differ := GetDiffer(types.ContractTypeOpenAPI, named(name))
		if differ == nil {
			t.Fatalf("missing differ alias %q", name)
		}
		result, err := differ("old.json", "new.json", nil)
		if err != nil || result.Contract != "schema replacement" {
			t.Fatalf("differ alias %q resolved incorrectly: %+v, %v", name, result, err)
		}
	}

	// Commands without placeholders, unknown and missing aliases, empty
	// strings, and differently cased contract names use the default.
	for _, override := range []types.Optional[types.ToolOverride]{
		defaultOverride, types.Null[types.ToolOverride](), named(""),
		named("exit 1"), named("odcs"), named("OPENAPI"), named("unknown"),
	} {
		linter := GetLinter(types.ContractTypeJSONSchema, override)
		differ := GetDiffer(types.ContractTypeJSONSchema, override)
		if linter == nil || differ == nil {
			t.Fatalf("missing default engine for %+v", override)
		}
		lint, _ := linter("schema.json", nil)
		diff, _ := differ("old.json", "new.json", nil)
		if lint.Contract != "schema replacement" || diff.Contract != "schema replacement" {
			t.Fatalf("override %+v bypassed the defaults", override)
		}
	}
	if GetLinter(types.ContractTypeODCS, defaultOverride) != nil ||
		GetDiffer(types.ContractTypeODCS, defaultOverride) != nil {
		t.Fatal("missing engine must return nil")
	}

	RegisterLinter(types.ContractTypeAsyncAPI, lintEngine("asyncapi"))
	RegisterDiffer(types.ContractTypeODCS, diffEngine("odcs"))
	lint, _ := GetLinter(types.ContractTypeOpenAPI, named("asyncapi"))("schema.yaml", nil)
	diff, _ := GetDiffer(types.ContractTypeOpenAPI, named("odcs"))("old.yaml", "new.yaml", nil)
	if lint.Contract != "asyncapi" || diff.Contract != "odcs" {
		t.Fatal("a registered custom contract type should be selectable by name")
	}
}

func clearRegistry[F any](t *testing.T, registry *engineRegistry[F]) {
	t.Helper()
	registry.mu.Lock()
	engines, order := registry.engines, registry.order
	registry.engines, registry.order = nil, nil
	registry.mu.Unlock()
	t.Cleanup(func() {
		registry.mu.Lock()
		registry.engines, registry.order = engines, order
		registry.mu.Unlock()
	})
}

func TestConcurrentRegistryAccess(t *testing.T) {
	var registry engineRegistry[int]
	var group sync.WaitGroup
	for i := range 100 {
		group.Go(func() {
			contractType := types.ContractTypes[i%len(types.ContractTypes)]
			registry.register(contractType, i)
			registry.get(contractType)
			registry.registeredTypes()
		})
	}
	group.Wait()
	if len(registry.registeredTypes()) != len(types.ContractTypes) {
		t.Fatal("concurrent registration produced duplicate or missing entries")
	}
}

func TestCustomCommandPlaceholders(t *testing.T) {
	tests := []struct {
		template, placeholder, value, want string
	}{
		{"command {spec} {spec}", "{spec}", "my file", "command my file {spec}"},
		{"before{spec}after", "{spec}", "$$/$&/$`/$'", "before$/{spec}/before/afterafter"},
		{"missing", "{spec}", "file", "missing"},
	}
	for _, test := range tests {
		if got := replacePlaceholder(test.template, test.placeholder, test.value); got != test.want {
			t.Errorf("replacePlaceholder(%q, %q, %q) = %q, want %q", test.template, test.placeholder, test.value, got, test.want)
		}
	}
}

func TestCustomEngineExecution(t *testing.T) {
	command := func(template string) types.Optional[types.ToolOverride] {
		return types.Some(types.StringOverride(template))
	}

	// Placeholder commands work without a registered engine, use only the
	// first instance of each placeholder, and preserve shell parsing.
	linter := GetLinter(types.ContractTypeODCS, command("echo error: {spec} {spec}"))
	if linter == nil {
		t.Fatal("custom linter was unavailable")
	}
	result, err := linter("my-spec.json", types.LintOptions{"ruleset": "ignored"})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, result, `{"contract":"","specPath":"","errors":[{"path":"","message":"error: my-spec.json {spec}","severity":"error"}],"warnings":[]}`)

	differ := GetDiffer(types.ContractTypeODCS, command("echo removed {old} {new} {old} {new}"))
	if differ == nil {
		t.Fatal("custom differ was unavailable")
	}
	diff, err := differ("before", "after", types.DiffOptions{"includeMetadata": true})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, diff, `{"contract":"","changes":[{"path":"","severity":"breaking","category":"unknown-change","message":"removed before after {old} {new}"}],
		"summary":{"breaking":1,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"major"}`)

	for _, template := range []string{"echo {old}", "echo {new}"} {
		differ := GetDiffer(types.ContractTypeODCS, command(template))
		if differ == nil {
			t.Fatalf("custom differ unavailable for %q", template)
		}
		diff, err := differ("before", "after", nil)
		if err != nil || len(diff.Changes) != 1 {
			t.Fatalf("custom differ %q failed: %+v, %v", template, diff, err)
		}
	}
}

// Mirrors the marker-file and actual fixture arguments in the unchanged
// tests/e2e/11-custom-commands.test.ts oracle.
func TestCustomEngineMarkerFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("legacy oracle uses bash scripts")
	}
	dir := t.TempDir()
	fixtureDir, err := filepath.Abs(filepath.Join("..", "..", "..", "tests", "fixtures", "openapi"))
	if err != nil {
		t.Fatal(err)
	}
	oldSpec := filepath.Join(dir, ".contractual", "snapshots", "petstore.yaml")
	newSpec := filepath.Join(dir, "specs", "petstore.yaml")
	for source, dest := range map[string]string{
		"petstore-base.yaml":                       oldSpec,
		"petstore-nonbreaking-endpoint-added.yaml": newSpec,
	} {
		data, err := os.ReadFile(filepath.Join(fixtureDir, source))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	lintMarker := filepath.Join(dir, "lint-marker.txt")
	diffMarker := filepath.Join(dir, "breaking-marker.txt")

	lintScript := filepath.Join(dir, "custom-lint.sh")
	diffScript := filepath.Join(dir, "custom-breaking.sh")
	if err := os.WriteFile(lintScript, []byte("echo \"Custom lint executed for: $1\"\nprintf '%s' \"$1\" > \"$2\"\nexit 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(diffScript, []byte("echo \"Comparing old: $1 with new: $2\"\nprintf '%s\\n%s' \"$1\" \"$2\" > \"$3\"\nexit 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	lint := GetLinter(types.ContractTypeOpenAPI, types.Some(types.StringOverride(
		"sh \""+lintScript+"\" \"{spec}\" \""+lintMarker+"\"",
	)))
	result, err := lint(oldSpec, nil)
	if err != nil || len(result.Errors) != 0 || len(result.Warnings) != 1 {
		t.Fatalf("unexpected custom lint result: %+v, %v", result, err)
	}
	diff := GetDiffer(types.ContractTypeOpenAPI, types.Some(types.StringOverride(
		"sh \""+diffScript+"\" \"{old}\" \"{new}\" \""+diffMarker+"\"",
	)))
	diffResult, err := diff(oldSpec, newSpec, nil)
	if err != nil || diffResult.SuggestedBump != types.SuggestedBumpNone || len(diffResult.Changes) != 1 {
		t.Fatalf("unexpected custom diff result: %+v, %v", diffResult, err)
	}
	for path, want := range map[string]string{lintMarker: oldSpec, diffMarker: oldSpec + "\n" + newSpec} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("marker %s: got %q, %v; want %q", path, data, err, want)
		}
	}
}
