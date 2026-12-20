// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"errors"
	"io"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/cli/config"
)

func TestYAMLConfigDiagnostics(t *testing.T) {
	cases := []struct {
		name, source, message string
	}{
		{
			name:    "unfinished flow sequence",
			source:  "contracts: [\n",
			message: "Flow sequence in block collection must be sufficiently indented and end with a ] at line 2, column 1:\n\ncontracts: [\n\n^\n",
		},
		{
			name:    "duplicate root key",
			source:  "contracts: []\ncontracts: []\n",
			message: "Map keys must be unique at line 2, column 1:\n\ncontracts: []\ncontracts: []\n^\n",
		},
		{
			name:    "nested compact mapping",
			source:  "contracts:\n - name: a\n    type: json-schema\n",
			message: "Nested mappings are not allowed in compact mappings at line 2, column 10:\n\n - name: a\n         ^\n",
		},
		{
			name:    "unresolved alias",
			source:  "contracts: *missing\n",
			message: "Unresolved alias (the anchor must be set before the alias): missing",
		},
		{
			name:    "unfinished flow map",
			source:  "contracts: {a: 1\n",
			message: "Flow map in block collection must be sufficiently indented and end with a } at line 2, column 1:\n\ncontracts: {a: 1\n\n^\n",
		},
		{
			name:    "unfinished quote",
			source:  "contracts: \"unfinished\n",
			message: "Missing closing \"quote at line 2, column 1:\n\ncontracts: \"unfinished\n\n^\n",
		},
		{
			name:    "nested duplicate key",
			source:  "contracts:\n  - name: a\n    name: b\n",
			message: "Map keys must be unique at line 3, column 5:\n\n  - name: a\n    name: b\n    ^\n",
		},
		{
			name:    "over-indented later mapping",
			source:  "contracts:\n  - name: api\n    type: json-schema\n     path: foo.json\n",
			message: "Nested mappings are not allowed in compact mappings at line 3, column 11:\n\n    type: json-schema\n          ^\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := write(t, t.TempDir(), "contractual.yaml", c.source)
			_, err := config.LoadConfigFromPath(path, io.Discard)
			var cfgError *config.ConfigError
			want := "Failed to parse " + path + ": " + c.message
			if !errors.As(err, &cfgError) || cfgError.Error() != want {
				t.Fatalf("got %q, want %q", err, want)
			}
		})
	}
}

func TestYAMLConfigDiagnosticChecksDoNotRejectValidYAML(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "api.json", "{}")
	path := write(t, dir, "contractual.yaml", `contracts:
  - name: &api api
    type: json-schema
    path: api.json
    generate:
      - 'echo [unfinished literal'
      - *api
`)
	cfg, err := config.LoadConfigFromPath(path, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	commands := cfg.Contracts[0].Generate.Or(nil)
	if len(commands) != 2 || commands[0] != "echo [unfinished literal" || commands[1] != "api" {
		t.Fatalf("unexpected commands: %v", commands)
	}
}
