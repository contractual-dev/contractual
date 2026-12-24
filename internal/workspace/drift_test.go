// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration || beta_drift

package workspace

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

func driftProject(enabled bool, npm string) fstest.MapFS {
	const dir = ".contractual/contracts/payments-api/"
	return fstest.MapFS{
		"contractual.yaml":   {Data: []byte(fmt.Sprintf("contracts:\n  payments-api:\n    syncVersion: %t\n", enabled))},
		dir + "version.json": {Data: []byte(`{"version":"2.4.0"}`)},
		dir + "openapi.yaml": {Data: []byte("openapi: 3.1.0\ninfo: {title: Payments, version: 1.0.0}\npaths: {}\n")},
		dir + "package.json": {Data: []byte(fmt.Sprintf(`{"name":"@acme/payments-api","version":"%s","description":"keep"}`, npm))},
	}
}

// I1, C09, workspace-discovery.feature. Run the validation portion separately
// with -tags beta_drift while the edit planner is under development.
func TestVersionDrift(t *testing.T) {
	for _, tc := range []struct {
		name       string
		enabled    bool
		npm, stale string
	}{
		{"npm drift", false, "2.3.0", "2.3.0"},
		{"managed OpenAPI drift", true, "2.4.0", "1.0.0"},
		{"unmanaged OpenAPI drift", false, "2.4.0", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, problem := Inspect(driftProject(tc.enabled, tc.npm))
			if tc.stale == "" {
				if problem != nil || len(project.Contracts) != 1 || project.Contracts[0].Version != "2.4.0" {
					t.Fatalf("unmanaged info.version affected inspection: %+v, %v", project, problem)
				}
				return
			}
			if problem == nil {
				t.Fatal("project inspection accepted drift in a managed version")
			}
			for _, part := range []string{tc.stale, "2.4.0", "sync payments-api"} {
				if !strings.Contains(problem.Error(), part) {
					t.Errorf("missing %q in %v", part, problem)
				}
			}
		})
	}
}
