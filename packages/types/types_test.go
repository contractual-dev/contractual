// SPDX-License-Identifier: Apache-2.0

package types_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

// Compare wire objects without assuming any object member order or losing
// precision while inspecting numbers.
func assertJSON(t *testing.T, value any, expected string) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	decode := func(data []byte) any {
		var result any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if err := decoder.Decode(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if actual, want := decode(encoded), decode([]byte(expected)); !reflect.DeepEqual(actual, want) {
		t.Errorf("got %s, want %s", encoded, expected)
	}
}

func TestWireRoundTrips(t *testing.T) {
	cases := []struct {
		name  string
		value any
		wire  string
	}{
		{
			"configuration", &types.ContractualConfig{},
			`{"contracts":[
				{"name":"orders","type":"openapi","path":"spec.yaml","lint":false,"breaking":"mydiff {old} {new}","syncVersion":false,"generate":[]},
				{"name":"events","type":"asyncapi","path":"events.yml","lint":"","breaking":null,"syncVersion":null},
				{"name":"data","type":"odcs","path":"data.yml","generate":null},
				{"name":"schema","type":"json-schema","path":"schema.json"}],
				"versioning":{"mode":"fixed"},"changeset":{"autoDetect":false,"requireOnPR":null},
				"ai":{"provider":"anthropic","model":"","features":{"explain":false,"changelog":true,"enhance":null}}}`,
		},
		{
			"resolved configuration", &types.ResolvedConfig{},
			`{"contracts":[{"name":"orders","type":"openapi","path":"orders.yaml","absolutePath":"/repo/orders.yaml","lint":false}],
				"configDir":"/repo","configPath":"/repo/contractual.yaml","ai":null}`,
		},
		{
			"diff result", &types.DiffResult{},
			`{"contract":"orders","changes":[
				{"path":"/properties/a~1b~0c","severity":"breaking","category":"property-removed","message":"removed","oldValue":null},
				{"path":"","severity":"patch","category":"metadata","message":"changed","oldValue":false,"newValue":0},
				{"path":"/items","severity":"non-breaking","category":"property-added","message":"added","newValue":{"values":[null,false,0,"",[],{},9007199254740993],"nested":{"10":[],"2":null}}}],
				"summary":{"breaking":1,"nonBreaking":1,"patch":1,"unknown":0},"suggestedBump":"major"}`,
		},
		{
			"raw change", &types.RawChange{},
			`{"path":"/properties/name","type":"property-added","oldValue":null,"newValue":{},"schemaDirection":"output",
				"enumConstraintEquivalent":false,"propertyAddition":{"name":"name","oldParent":{"properties":{}},
				"newParent":{"properties":{"name":{"const":9007199254740993}}},"uncertain":false,"disjointOneOf":null,"schemaDialects":[null,"",false,[]]}}`,
		},
		{
			"lint result", &types.LintResult{},
			`{"contract":"orders","specPath":"/repo/orders.yaml","errors":[],"warnings":[
				{"path":"4:2","message":"warn","rule":"","severity":"warning"},
				{"path":"/info/title","message":"warn","severity":"warning"},
				{"path":"","message":"warn","rule":null,"severity":"warning"}]}`,
		},
		{
			"per-contract versions", &types.ContractVersionsFile{},
			`{"current":"1.0.0","versions":[
				{"version":"0.1.0","released":"2026-02-01T10:00:00Z"},
				{"version":"0.2.0","released":"2026-02-05T14:30:00.000+02:00","changesets":[]},
				{"version":"0.3.0","released":"2026-02-06T00:00:00.1200Z","changesets":null},
				{"version":"1.0.0","released":"2026-02-07T00:00:00Z","changesets":["brave-tigers-fly"]}]}`,
		},
		{
			"legacy versions", &types.VersionsFile{},
			`{"orders":{"version":"1.0.0-beta.2","released":"2026-03-10T10:00:00.000Z"},
				"events":{"version":"2.0.0"},"legacy":{"version":"0.1.0","released":null},
				"empty":{"version":"0.0.1","released":""}}`,
		},
		{
			"changeset file", &types.ChangesetFile{},
			`{"filename":"brave-tigers-fly.md","path":"/repo/.contractual/changesets/brave-tigers-fly.md","bumps":{"orders":"major","events":"minor"},"body":"## orders\nRemoved a field\n"}`,
		},
		{
			"version command", &types.VersionCommandResult{},
			`{"bumps":[{"contract":"orders","oldVersion":"1.0.0","newVersion":"1.0.1","bumpType":"patch","changes":""}],"consumedChangesets":[],"changelog":""}`,
		},
		{
			"lint command", &types.LintCommandResult{},
			`{"success":false,"results":[],"errorCount":0,"warningCount":0}`,
		},
		{
			"breaking command", &types.BreakingCommandResult{},
			`{"hasBreaking":false,"results":[],"suggestedBump":"none"}`,
		},
		{
			"changeset command", &types.ChangesetCommandResult{},
			`{"created":false,"path":null,"bumps":{}}`,
		},
		{
			"status command", &types.StatusCommandResult{},
			`{"versions":{"orders":"1.0.0"},"pendingChangesets":["brave-tigers-fly.md"],"pendingBumps":{"orders":{"current":"1.0.0","next":"2.0.0","bumpType":"major"}},"hasUncommittedChanges":false}`,
		},
		{
			"prerelease state", &types.PreReleaseState{},
			`{"tag":"beta","enteredAt":"2026-03-10T10:00:00.000Z","initialVersions":{"orders":"1.2.0"}}`,
		},
		{
			"lint options", &types.LintOptions{},
			`{"ruleset":"","custom":{"enabled":false,"includes":[],"number":9007199254740993,"nullable":null}}`,
		},
		{
			"diff options", &types.DiffOptions{},
			`{"includeMetadata":false,"custom":[{},0,null,false,[],""]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := json.Unmarshal([]byte(tc.wire), tc.value); err != nil {
				t.Fatal(err)
			}
			assertJSON(t, tc.value, tc.wire)
		})
	}
}

func TestOptionalPresence(t *testing.T) {
	var change types.RawChange
	if err := json.Unmarshal([]byte(`{"path":"","type":"enum-added","newValue":null,"enumConstraintEquivalent":false}`), &change); err != nil {
		t.Fatal(err)
	}
	if change.OldValue.IsSet() || change.OldValue.IsNull() {
		t.Fatal("oldValue is absent")
	}
	if !change.NewValue.IsSet() || !change.NewValue.IsNull() {
		t.Fatal("newValue is explicitly null")
	}
	if _, ok := change.NewValue.Get(); ok {
		t.Fatal("null has no non-null value")
	}
	if value, ok := change.EnumConstraintEquivalent.Get(); !ok || value || change.EnumConstraintEquivalent.Or(true) {
		t.Fatal("enumConstraintEquivalent is explicitly false")
	}
	if !types.Some[any](nil).IsNull() {
		t.Fatal("a present nil interface should represent explicit null")
	}
	change.OldValue = types.Some[any]("")
	change.NewValue = types.Some[any](0)
	assertJSON(t, change, `{"path":"","type":"enum-added","oldValue":"","newValue":0,"enumConstraintEquivalent":false}`)

	contract := types.ContractDefinition{
		Name: "orders", Type: types.ContractTypeOpenAPI, Path: "orders.yaml",
		Lint: types.Some(types.DisabledOverride()), Breaking: types.Some(types.StringOverride("")),
		SyncVersion: types.Some(false), Generate: types.Some(types.Array[string]{}),
	}
	assertJSON(t, contract, `{"name":"orders","type":"openapi","path":"orders.yaml","lint":false,"breaking":"","syncVersion":false,"generate":[]}`)
	if value, ok := contract.Lint.Get(); !ok || !value.Disabled() {
		t.Fatal("lint should be disabled")
	}
	if value, ok := contract.Breaking.Or(types.DisabledOverride()).Command(); !ok || value != "" {
		t.Fatal("breaking should be an empty string command")
	}
	contract.Generate = types.Null[types.Array[string]]()
	contract.Lint = types.Optional[types.ToolOverride]{}
	assertJSON(t, contract, `{"name":"orders","type":"openapi","path":"orders.yaml","breaking":"","syncVersion":false,"generate":null}`)
}

func TestEmptyCollections(t *testing.T) {
	assertJSON(t, types.ContractualConfig{}, `{"contracts":[]}`)
	assertJSON(t, types.DiffResult{SuggestedBump: types.SuggestedBumpNone}, `{"contract":"","changes":[],"summary":{"breaking":0,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"none"}`)
	assertJSON(t, types.LintResult{}, `{"contract":"","specPath":"","errors":[],"warnings":[]}`)
	assertJSON(t, types.VersionCommandResult{}, `{"bumps":[],"consumedChangesets":[]}`)
	assertJSON(t, types.StatusCommandResult{}, `{"versions":{},"pendingChangesets":[],"pendingBumps":{},"hasUncommittedChanges":false}`)
	var config types.ContractualConfig
	if err := json.Unmarshal([]byte(`{"contracts":null}`), &config); err == nil {
		t.Fatal("required collection should reject null")
	}
}

func TestWireHTMLEscaping(t *testing.T) {
	const text = "<tag>& é שלום 🚀 \" \\ \u2028\u2029"
	const quoted = `"<tag>& é שלום 🚀 \" \\ \u2028\u2029"`
	const raw = `{"z":"<tag>&","a":[1.0,"🚀"]}`
	cases := []struct {
		name     string
		value    any
		expected string
	}{
		{"optional string", types.Some(text), quoted},
		{"optional raw JSON", types.Some[any](json.RawMessage(raw)), raw},
		{"array", types.Array[string]{text}, `[` + quoted + `]`},
		{"object", types.Object[string]{"<key>&": text}, `{"<key>&":` + quoted + `}`},
		{"override", types.StringOverride(text), quoted},
		{"nested wrappers", types.Some(types.Array[types.Object[types.ToolOverride]]{
			{"<key>&": types.StringOverride(text)},
		}), `[{"<key>&":` + quoted + `}]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buffer bytes.Buffer
			encoder := json.NewEncoder(&buffer)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(tc.value); err != nil {
				t.Fatal(err)
			}
			if got := buffer.String(); got != tc.expected+"\n" {
				t.Errorf("got %q, want %q", got, tc.expected+"\n")
			}
		})
	}

	// A caller using default JSON escaping still controls the final output.
	encoded, err := json.Marshal(types.Some(types.StringOverride("<tag>&")))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(encoded), `"\u003ctag\u003e\u0026"`; got != want {
		t.Errorf("default encoder got %q, want %q", got, want)
	}
	if _, err := json.Marshal(types.Some[any](make(chan int))); err == nil {
		t.Fatal("expected an encoding error for an unsupported value")
	}
}

func TestToolOverrideRejectsOtherJSONTypes(t *testing.T) {
	for _, input := range []string{"true", "0", "123", "[]", "{}"} {
		t.Run(input, func(t *testing.T) {
			var contract types.ContractDefinition
			if err := json.Unmarshal([]byte(`{"lint":`+input+`}`), &contract); err == nil {
				t.Errorf("expected rejection of override %s", input)
			}
		})
	}
}

func TestEnumGuards(t *testing.T) {
	for _, value := range types.ContractTypes {
		if !types.IsContractType(value) || !types.IsContractType(string(value)) {
			t.Errorf("contract type rejected: %s", value)
		}
	}
	for _, value := range []types.ChangeSeverity{types.SeverityBreaking, types.SeverityNonBreaking, types.SeverityPatch, types.SeverityUnknown} {
		if !types.IsChangeSeverity(value) || !types.IsChangeSeverity(string(value)) {
			t.Errorf("change severity rejected: %s", value)
		}
	}
	for _, value := range []types.BumpType{types.BumpMajor, types.BumpMinor, types.BumpPatch} {
		if !types.IsBumpType(value) || !types.IsBumpType(string(value)) {
			t.Errorf("bump type rejected: %s", value)
		}
	}
	for _, invalid := range []any{nil, true, 0, "", "constructor", "toString", "none", []string{"major"}} {
		if types.IsContractType(invalid) || types.IsChangeSeverity(invalid) || types.IsBumpType(invalid) || types.IsChangeType(invalid) {
			t.Errorf("invalid enum input accepted: %#v", invalid)
		}
	}
}

func TestChangeTypeSeverityCompatibility(t *testing.T) {
	// All categories and their original default classifications, grouped by the
	// exact wire severity from packages/types/governance.ts.
	groups := map[types.ChangeSeverity]string{
		types.SeverityBreaking: `property-removed required-added type-changed type-narrowed enum-value-removed enum-added
			constraint-tightened additional-properties-denied items-changed min-items-increased max-items-decreased ref-target-changed
			dependent-required-added anyof-option-added oneof-option-added allof-member-added not-schema-changed path-removed
			operation-removed parameter-required-added parameter-removed parameter-required-changed request-body-removed request-body-required-added media-type-removed response-removed security-changed`,
		types.SeverityNonBreaking: `property-added required-removed type-widened enum-value-added enum-removed constraint-loosened
			additional-properties-allowed additional-properties-changed dependent-required-removed anyof-option-removed oneof-option-removed
			allof-member-removed parameter-added path-added operation-added request-body-added request-body-required-removed media-type-added response-added server-changed`,
		types.SeverityPatch: `format-added format-removed format-changed description-changed title-changed default-changed examples-changed
			deprecated-changed read-only-changed write-only-changed content-encoding-changed content-media-type-changed content-schema-changed`,
		types.SeverityUnknown: `property-names-changed dependent-schemas-changed unevaluated-properties-changed unevaluated-items-changed
			min-contains-changed max-contains-changed if-then-else-changed composition-changed parameter-schema-changed response-schema-changed media-schema-added media-schema-removed media-schema-changed unknown-change`,
	}
	expected := make(map[types.ChangeType]types.ChangeSeverity)
	for severity, group := range groups {
		for _, name := range strings.Fields(group) {
			category := types.ChangeType(name)
			expected[category] = severity
			if !types.IsChangeType(category) || !types.IsChangeType(name) {
				t.Errorf("change type rejected: %s", name)
			}
		}
	}
	if !reflect.DeepEqual(types.ChangeTypeSeverity, expected) {
		t.Errorf("default severity mismatch: got %v, want %v", types.ChangeTypeSeverity, expected)
	}
}
