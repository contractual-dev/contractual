// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/cli/config"
	"github.com/contractual-dev/contractual/native/packages/types"
)

func TestValidationDiagnostics(t *testing.T) {
	cases := []struct{ input, formatted string }{
		{`{"contracts":[{"name":"api","type":"openapi","path":"a.yaml"}]}`, ""},
		{`{"contracts":[{"name":"api","type":"openapi","path":"a.yaml","lint":false,"breaking":false,"syncVersion":false}]}`, ""},
		{`{"contracts":[{"name":"api","type":"asyncapi","path":"","generate":[]},{"name":"api","type":"odcs","path":""}],"versioning":{},"changeset":{},"ai":{"features":{}}}`, ""},
		{`{}`, "  /: must have required property 'contracts'"},
		{`null`, "  /: must be object"},
		{`{"extra":true,"contracts":[{"name":"BAD","type":"unknown","lint":true,"extra":1,"syncVersion":null}],"versioning":{"mode":"oops"}}`,
			`  /: must NOT have additional properties
  /contracts/0: must have required property 'path'
  /contracts/0: must NOT have additional properties
  /contracts/0/name: must match pattern "^[a-z][a-z0-9-]*$"
  /contracts/0/type: must be equal to one of the allowed values
  /contracts/0/lint: must be string
  /contracts/0/lint: must be equal to constant
  /contracts/0/lint: must match exactly one schema in oneOf
  /contracts/0/syncVersion: must be boolean
  /versioning/mode: must be equal to one of the allowed values`},
		{`{"ai":{"provider":"no"},"changeset":{"autoDetect":1},"versioning":{"mode":null},"contracts":[]}`,
			`  /contracts: must NOT have fewer than 1 items
  /versioning/mode: must be string
  /versioning/mode: must be equal to one of the allowed values
  /changeset/autoDetect: must be boolean
  /ai/provider: must be equal to one of the allowed values`},
		{`{"contracts":[{"name":"api","type":"openapi","path":"a.yaml","lint":null}]}`,
			`  /contracts/0/lint: must be string
  /contracts/0/lint: must be boolean
  /contracts/0/lint: must be equal to constant
  /contracts/0/lint: must match exactly one schema in oneOf`},
		{`{"contracts":[{"name":"../../outside","type":false,"path":null,"generate":[null,5],"breaking":true}],"ai":{"features":{"explain":"true","unexpected":1}}}`,
			`  /contracts/0/name: must match pattern "^[a-z][a-z0-9-]*$"
  /contracts/0/type: must be string
  /contracts/0/type: must be equal to one of the allowed values
  /contracts/0/path: must be string
  /contracts/0/breaking: must be string
  /contracts/0/breaking: must be equal to constant
  /contracts/0/breaking: must match exactly one schema in oneOf
  /contracts/0/generate/0: must be string
  /contracts/0/generate/1: must be string
  /ai/features: must NOT have additional properties
  /ai/features/explain: must be boolean`},
		{`{"contracts":"string"}`, "  /contracts: must be array"},
	}
	for _, c := range cases {
		t.Run(c.input, func(t *testing.T) {
			var value any
			if err := json.Unmarshal([]byte(c.input), &value); err != nil {
				t.Fatal(err)
			}
			result := config.ValidateConfig(value)
			if result.Valid != (c.formatted == "") || config.IsValidConfig(value) != result.Valid {
				t.Fatalf("wrong validity: %+v", result)
			}
			if got := config.FormatValidationErrors(result.Errors); got != c.formatted {
				t.Fatalf("got:\n%s\nwant:\n%s", got, c.formatted)
			}
			if result.Errors == nil {
				t.Fatal("errors must serialize as an array")
			}
		})
	}
}

func write(t *testing.T, dir, path, content string) string {
	t.Helper()
	path = filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigDiscoveryAndLoad(t *testing.T) {
	dir := t.TempDir()
	if got := config.FindConfigFile(dir); got != "" {
		t.Fatalf("unexpected config %s", got)
	}
	if _, err := config.LoadConfig(dir); err == nil || err.Error() != "No contractual.yaml found. Run `contractual init` to get started." {
		t.Fatalf("unexpected missing config error: %v", err)
	}
	yml := write(t, dir, "contractual.yml", "contracts: []")
	child := filepath.Join(dir, "src")
	if err := os.MkdirAll(child, 0755); err != nil {
		t.Fatal(err)
	}
	if got := config.FindConfigFile(filepath.Join(child, "deep")); got != "" {
		t.Fatalf("discovery must retain the legacy immediate-parent boundary, found %q", got)
	}
	if got := config.FindConfigFile(child); got != yml {
		t.Fatalf("found %q, want %q", got, yml)
	}
	spec := write(t, dir, "specs/my api spec.yaml", "openapi: 3.0.0")
	root := write(t, dir, "contractual.yaml", `contracts:
  - name: api-v2-beta
    type: openapi
    path: specs/my api spec.yaml
    lint: false
    breaking: 'echo {old} {new}'
    syncVersion: false
    generate: [generate]
  - name: events
    type: asyncapi
    path: specs/missing.yaml
  - name: missing-glob
    type: odcs
    path: schemas/*.yaml
versioning:
  mode: fixed
changeset:
  autoDetect: true
  requireOnPR: false
ai:
  provider: anthropic
  model: claude-3-sonnet
  features:
    explain: false
    changelog: true
    enhance: false
`)
	var warnings bytes.Buffer
	got, err := config.LoadConfigWithWarnings(child, &warnings)
	if err != nil {
		t.Fatal(err)
	}
	if got.ConfigPath != root || got.ConfigDir != dir || len(got.Contracts) != 2 || got.Contracts[0].AbsolutePath != spec {
		t.Fatalf("unexpected resolved config %+v", got)
	}
	contract := got.Contracts[0]
	if !contract.Lint.Or(types.StringOverride("default")).Disabled() ||
		contract.SyncVersion.Or(true) ||
		!reflect.DeepEqual(contract.Generate.Or(nil), types.Array[string]{"generate"}) ||
		got.Contracts[1].Lint.IsSet() || got.Contracts[1].SyncVersion.IsSet() {
		t.Fatalf("wrong optional values: %+v", got.Contracts)
	}
	if breaking, ok := contract.Breaking.Or(types.DisabledOverride()).Command(); !ok || breaking != "echo {old} {new}" {
		t.Fatalf("wrong breaking override: %q", breaking)
	}
	if got.Versioning.Or(types.VersioningConfig{}).Mode != "fixed" || got.Changeset.Or(types.ChangesetConfig{}).RequireOnPR.Or(true) ||
		got.AI.Or(types.AIConfig{}).Features.Or(types.AIFeatures{}).Explain.Or(true) {
		t.Fatalf("wrong nested options: %+v", got)
	}
	wantWarnings := "Warning: File not found \"specs/missing.yaml\" for contract \"events\"\nWarning: No files matched pattern \"schemas/*.yaml\" for contract \"missing-glob\"\n"
	if warnings.String() != wantWarnings {
		t.Fatalf("warnings = %q", warnings.String())
	}
	near := write(t, child, "contractual.yml", "contracts: []")
	if got := config.FindConfigFile(child); got != near {
		t.Fatalf("nearest config = %s", got)
	}
}

func TestEmptyVersioningSectionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "api.yaml", "openapi: 3.0.0")
	path := write(t, dir, "contractual.yaml", `contracts:
  - name: api
    type: openapi
    path: api.yaml
versioning: {}
`)

	resolved, err := config.LoadConfigFromPath(path, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if versioning, ok := resolved.Versioning.Get(); !ok || versioning.Mode != "" {
		t.Fatalf("unexpected versioning: %+v", resolved.Versioning)
	}
	encoded, err := json.Marshal(resolved)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatal(err)
	}
	if got := string(wire["versioning"]); got != "{}" {
		t.Fatalf("empty versioning round trip = %s, want {}", got)
	}
}

func TestConfigParseErrors(t *testing.T) {
	dir := t.TempDir()
	for _, s := range []string{"contracts: [invalid yaml", "contracts: []\ncontracts: []", "---\ncontracts: []\n---\ncontracts: []"} {
		path := write(t, dir, "contractual.yaml", s)
		_, err := config.ParseConfigFile(path)
		var configErr *config.ConfigError
		if !errors.As(err, &configErr) || !strings.HasPrefix(err.Error(), "Failed to parse "+path+":") {
			t.Fatalf("expected parse error, got %v", err)
		}
	}
	path := write(t, dir, "contractual.yaml", "")
	_, err := config.LoadConfigFromPath(path, io.Discard)
	if err == nil || err.Error() != "Invalid configuration in "+path+":\n  /: must be object" {
		t.Fatalf("unexpected validation error %v", err)
	}
	if _, err := config.ParseConfigFile(filepath.Join(dir, "absent.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing file, got %v", err)
	}
}

func resolve(t *testing.T, pattern, dir string) (types.Array[types.ResolvedContract], error) {
	t.Helper()
	return config.ResolveContractPaths(types.ContractualConfig{
		Contracts: types.Array[types.ContractDefinition]{{Name: "api", Type: types.ContractTypeOpenAPI, Path: pattern}},
	}, dir, io.Discard)
}

func TestGlobContractGuards(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ pattern, message string }{
		{strings.Repeat("{", 4500) + "x" + strings.Repeat("}", 4500) + "*", "1024 characters"},
		{strings.Repeat("x", 1024) + "*", "1024 characters"},
		{strings.Repeat("{", 33) + "x" + strings.Repeat("}", 33) + "*", "32 levels"},
		{strings.Repeat("(", 33) + "x" + strings.Repeat(")", 33) + "*", "32 levels"},
		{strings.Repeat("{(", 17) + "x" + strings.Repeat(")}", 17) + "*", "32 levels"},
		{strings.Repeat(`{"}"`, 33) + "*", "32 levels"},
		{strings.Repeat(`{[}]`, 33) + "*", "32 levels"},
		{strings.Repeat(`{\}`, 33) + "*", "32 levels"},
		{strings.Repeat("(}", 33) + "*", "32 levels"},
	}
	for _, c := range cases {
		_, err := resolve(t, c.pattern, dir)
		var configErr *config.ConfigError
		if !errors.As(err, &configErr) || !strings.Contains(err.Error(), "Glob for contract \"api\" exceeds "+c.message) || strings.Contains(err.Error(), c.pattern) {
			t.Fatalf("unexpected guard error: %v", err)
		}
	}
	limit := strings.Repeat("x", 1024-len(dir)-2) + "*"
	for _, pattern := range []string{
		limit,
		strings.Repeat("{", 32) + "x" + strings.Repeat("}", 32) + "*",
		strings.Repeat(`\{`, 40) + "x" + strings.Repeat(`\}`, 40) + "*",
		`"` + strings.Repeat("{", 40) + "x" + strings.Repeat("}", 40) + `"*`,
		"[" + strings.Repeat("{", 40) + "]*",
	} {
		if _, err := resolve(t, pattern, dir); err != nil {
			t.Fatalf("valid glob rejected: %v", err)
		}
	}
	if _, err := resolve(t, limit+"*", dir); err == nil {
		t.Fatal("resolved length guard failed")
	}
}

func TestGlobExpansionBounds(t *testing.T) {
	dir := t.TempDir()
	for _, pattern := range []string{strings.Repeat("{a,b}", 20) + "*", strings.Repeat("!(a)", 32) + "*"} {
		_, err := resolve(t, pattern, dir)
		var configErr *config.ConfigError
		if !errors.As(err, &configErr) || !strings.Contains(err.Error(), "exceeds") {
			t.Fatalf("expansion guard failed: %v", err)
		}
	}
}

func TestResolvePatternsAndDirectPaths(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "schemas/order.json", "{}")
	for _, p := range []string{
		"schemas/{order,other}.j*",
		"schemas/{order,{other,third}}.j*",
		"schemas/@(order|other).j*",
		"schemas/[o]rder.j*",
	} {
		got, err := resolve(t, p, dir)
		if err != nil || len(got) != 1 || got[0].AbsolutePath != file {
			t.Fatalf("pattern %s: %+v, %v", p, got, err)
		}
	}
	literal := "schemas/" + strings.Repeat("{", 40) + "order" + strings.Repeat("}", 40) + ".json"
	path := write(t, dir, literal, "{}")
	got, err := resolve(t, literal, dir)
	if err != nil || len(got) != 1 || got[0].AbsolutePath != path {
		t.Fatalf("literal path changed: %+v, %v", got, err)
	}
	outside := write(t, t.TempDir(), "external.json", "{}")
	for _, pattern := range []string{outside, filepath.Join(filepath.Dir(outside), "*.json")} {
		got, err := resolve(t, pattern, dir)
		if err != nil || len(got) != 1 || got[0].AbsolutePath != outside {
			t.Fatalf("absolute path failed: %+v %v", got, err)
		}
	}
}
