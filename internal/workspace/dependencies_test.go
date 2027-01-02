// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"reflect"
	"slices"
	"testing"
)

func TestDeclaredDependencies(t *testing.T) {
	services := []Service{
		{Name: "reporting", Consumes: []string{"payments", "@vendor/payments"}},
		{Name: "producer", Provides: []string{"payments"}},
		{Name: "checkout", Provides: []string{"checkout"}, Consumes: []string{"payments"}},
		{Name: "archiver", Consumes: []string{"checkout", "@vendor/payments"}},
		{Name: "gateway", Provides: []string{"payments"}},
	}
	want := map[string]Dependents{
		"payments":         {Providers: []string{"gateway", "producer"}, Consumers: []string{"checkout", "reporting"}},
		"@vendor/payments": {Consumers: []string{"archiver", "reporting"}},
		"checkout":         {Providers: []string{"checkout"}, Consumers: []string{"archiver"}},
	}
	for range 2 {
		got := DeclaredDependencies(services)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
		slices.Reverse(services)
	}
}
