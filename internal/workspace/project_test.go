// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// I1, C02, workspace-discovery.feature — several services can consume the same package.
func TestMixedConsumers(t *testing.T) {
	project, err := Inspect(fstest.MapFS{
		"contractual.yaml": {Data: []byte(`services:
  - name: billing
    provides: [payments-api]
  - name: checkout
    consumes: [payments-api, "@acme/inventory-api"]
  - name: reporting
    consumes: ["@acme/inventory-api"]
`)},
		".contractual/contracts/payments-api/openapi.json": {Data: []byte(`{"openapi":"3.0.3"}`)},
		".contractual/contracts/payments-api/version.json": {Data: []byte(`{"version":"2.4.0"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Project{
		Services: []Service{
			{Name: "billing", Provides: []string{"payments-api"}},
			{Name: "checkout", Consumes: []string{"payments-api", "@acme/inventory-api"}},
			{Name: "reporting", Consumes: []string{"@acme/inventory-api"}},
		},
		Contracts: []Contract{{Name: "payments-api", Type: "openapi", Entrypoint: "openapi.json", Version: "2.4.0"}},
	}
	if !reflect.DeepEqual(project, want) {
		t.Fatalf("expected one Git-only contract and shared external consumption, got %+v", project)
	}
}

// I1, C02, workspace-discovery.feature — invalid service declarations.
func TestInvalidServiceDeclarations(t *testing.T) {
	contracts := []Contract{{Name: "payments-api"}}
	for _, tt := range []struct {
		name     string
		services []Service
		want     string
	}{
		{"missing name", []Service{{}}, "missing a name"},
		{"duplicate service", []Service{{Name: "checkout"}, {Name: "checkout"}}, "duplicate service name"},
		{"duplicate consumption", []Service{{Name: "checkout", Consumes: []string{"payments-api", "payments-api"}}}, "duplicate consumes"},
		{"duplicate ownership", []Service{{Name: "billing", Provides: []string{"payments-api", "payments-api"}}}, "duplicate provides"},
		{"missing scope", []Service{{Name: "checkout", Consumes: []string{"@/orders-api"}}}, "invalid scoped npm package"},
		{"missing package", []Service{{Name: "checkout", Consumes: []string{"@acme/"}}}, "invalid scoped npm package"},
		{"unresolved owner", []Service{{Name: "billing", Provides: []string{"orders-api"}}}, "unresolved local contract"},
		{"external ownership", []Service{{Name: "billing", Provides: []string{"@acme/orders-api"}}}, "unresolved local contract"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateServices(tt.services, contracts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q diagnostic, got %v", tt.want, err)
			}
		})
	}
}

func TestRequireExplicitContractVersion(t *testing.T) {
	for _, record := range []string{`{}`, `{"version":"2.4"}`, `{"version":"next"}`, `invalid JSON`, `{"version":"1.0.0","version":"2.4.0"}`, `{"Version":"2.4.0"}`} {
		t.Run(record, func(t *testing.T) {
			_, err := Inspect(fstest.MapFS{
				".contractual/contracts/order/schema.json":  {},
				".contractual/contracts/order/version.json": {Data: []byte(record)},
			})
			if err == nil || !strings.Contains(err.Error(), "order/version.json") {
				t.Fatalf("expected version diagnostic, got %v", err)
			}
		})
	}
}

func TestRejectMalformedServiceConfig(t *testing.T) {
	for _, config := range []string{
		"Services: [{name: checkout, consumes: [orders-api]}]",
		"services: []\nSERVICES: [{name: checkout, consumes: [orders-api]}]",
		"Contracts: [{name: orders-api}]",
		"services: [{name: checkout, consumes: null}]",
		"services: [{name: checkout, Consumes: [orders-api], consumes: []}]",
		"services: [{name: checkout, consumes: [12]}]",
		"contracts: [{name: orders-api, path: old.yaml, type: openapi}]",
	} {
		t.Run(config, func(t *testing.T) {
			_, issue := Inspect(fstest.MapFS{"contractual.yaml": {Data: []byte(config)}})
			if issue == nil || issue.Code != "invalid-config" || issue.Location != "contractual.yaml" {
				t.Fatalf("expected configuration diagnostic, got %v", issue)
			}
		})
	}
}
