// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"strings"
	"testing"
)

func TestOnlyContractListsUseLegacyCommands(t *testing.T) {
	for _, tt := range []struct {
		config string
		legacy bool
	}{
		{`services: [{name: checkout, consumes: ["@acme/inventory-api"]}]`, false},
		{`contracts: {payments-api: {entrypoint: schema.json}}`, false},
		{`contracts: [{name: payments-api, type: openapi, path: specs/payments.yaml}]`, true},
		{`contracts: []`, true},
	} {
		if got := IsLegacyConfig([]byte(tt.config)); got != tt.legacy {
			t.Errorf("legacy routing for %q = %t, want %t", tt.config, got, tt.legacy)
		}
	}
}

// C03, workspace-discovery.feature
func TestCompetingEntrypoints(t *testing.T) {
	candidates := []string{"openapi.yaml", "schema.json"}
	_, _, err := ResolveEntrypoint(candidates, "")
	if err == nil || !strings.Contains(err.Error(), "openapi.yaml") || !strings.Contains(err.Error(), "schema.json") {
		t.Fatalf("expected ambiguity identifying both entrypoints, got %v", err)
	}

	for _, tt := range []struct{ name, kind string }{
		{"schema.json", "json-schema"},
		{"openapi.yaml", "openapi"},
	} {
		name, kind, err := ResolveEntrypoint(candidates, tt.name)
		if err != nil || name != tt.name || kind != tt.kind {
			t.Errorf("selecting %q should yield that file as %s, got %q, %q, %v", tt.name, tt.kind, name, kind, err)
		}
	}
	if _, _, err := ResolveEntrypoint(candidates, "openapi.json"); err == nil {
		t.Error("accepted an override absent from the contract")
	}
}

// C01 and C03, workspace-discovery.feature
func TestInitialVersionChoices(t *testing.T) {
	for _, tt := range []struct {
		version string
		valid   bool
	}{
		{"next", false},
		{"2.4", false},
		{"2.4.0-rc.1", true},
	} {
		t.Run(tt.version, func(t *testing.T) {
			choices := InitialVersionChoices(tt.version)
			if !slices.Contains(choices, "0.1.0") || !slices.Contains(choices, "custom") ||
				slices.Contains(choices, tt.version) != tt.valid || (!tt.valid && len(choices) != 2) {
				t.Errorf("unexpected choices for %q: %v", tt.version, choices)
			}
		})
	}
}
