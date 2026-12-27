// SPDX-License-Identifier: Apache-2.0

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

// I1, C09, workspace-discovery.feature. Inspection never repairs a mismatch.
func TestVersionDrift(t *testing.T) {
	for _, tc := range []struct {
		name       string
		enabled    bool
		npm, stale string
		file, key  string
	}{
		{"npm drift", false, "2.3.0", "2.3.0", "package.json", "version"},
		{"managed OpenAPI drift", true, "2.4.0", "1.0.0", "openapi.yaml", "info.version"},
		{"unmanaged OpenAPI drift", false, "2.4.0", "", "", ""},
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
			if problem.Code != "version-drift" || problem.Location != contractsDir+"/payments-api/"+tc.file {
				t.Fatalf("wrong drift diagnostic: %+v", problem)
			}
			for _, part := range []string{tc.key, tc.stale, "2.4.0", "sync payments-api"} {
				if !strings.Contains(problem.Error(), part) {
					t.Errorf("missing %q in %v", part, problem)
				}
			}
		})
	}
}

func TestVersionDriftWithoutManifest(t *testing.T) {
	const dir = contractsDir + "/payments-api/"
	root := driftProject(true, "2.4.0")
	delete(root, dir+"package.json")
	delete(root, dir+"openapi.yaml")
	root[dir+"openapi.json"] = &fstest.MapFile{Data: []byte(`{"openapi":"3.1.0","info":{"version":"2.3.0"}}`)}
	if _, issue := Inspect(root); issue == nil || issue.Code != "version-drift" || issue.Location != dir+"openapi.json" {
		t.Fatalf("expected managed JSON document drift, got %v", issue)
	}
	root[dir+"openapi.json"].Data = []byte(`{"openapi":"3.1.0","info":{"version":"2.4.0"}}`)
	if _, issue := Inspect(root); issue != nil {
		t.Fatal(issue)
	}
	root[dir+"schema.json"] = &fstest.MapFile{Data: []byte(`{"type":"string"}`)}
	root["contractual.yaml"].Data = []byte("contracts:\n  payments-api: {entrypoint: schema.json, syncVersion: true}\n")
	if _, issue := Inspect(root); issue != nil {
		t.Fatalf("OpenAPI synchronization applied to JSON Schema: %v", issue)
	}
}

func TestInvalidManagedFields(t *testing.T) {
	for _, tc := range []struct {
		file, body, code string
	}{
		{"contractual.yaml", "contracts:\n  payments-api: {syncVersion: 'false'}\n", "invalid-config"},
		{"package.json", `{"name":"@acme/payments-api"}`, "invalid-package"},
		{"package.json", `{"name":"@acme/payments-api","version":42}`, "invalid-package"},
		{"openapi.yaml", "info: {version: null}", "invalid-entrypoint"},
		{"openapi.yaml", "openapi: 3.1.0", "invalid-entrypoint"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			root := driftProject(true, "2.4.0")
			filename := tc.file
			if filename != "contractual.yaml" {
				filename = contractsDir + "/payments-api/" + tc.file
			}
			root[filename].Data = []byte(tc.body)
			if _, issue := Inspect(root); issue == nil || issue.Code != tc.code || issue.Location != filename {
				t.Fatalf("want %s at %s, got %v", tc.code, filename, issue)
			}
		})
	}
}
