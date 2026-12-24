// SPDX-License-Identifier: Apache-2.0

//go:build beta_integration

package workspace

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/types"
)

// I1, C05, workspace-discovery.feature — only references to the selected contract prevent removal.
func TestRemovalReferences(t *testing.T) {
	for _, tc := range []struct {
		name, service, frontmatter string
		blocked                    bool
	}{
		{"shared changeset", "", "orders-api: patch\npayments-api: minor", true},
		{"provides payments", "provides: [payments-api]", "", true},
		{"consumes payments", "consumes: [payments-api]", "", true},
		{"orders changeset only", "", "orders-api: patch", false},
		{"consumes orders", "consumes: [orders-api]", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fstest.MapFS{
				".contractual/contracts/payments-api/openapi.yaml": {},
				".contractual/contracts/payments-api/version.json": {Data: []byte(`{"version":"2.4.0"}`)},
				".contractual/contracts/orders-api/schema.json":    {},
				".contractual/contracts/orders-api/version.json":   {Data: []byte(`{"version":"1.8.2"}`)},
			}
			if tc.service != "" {
				root["contractual.yaml"] = &fstest.MapFile{Data: []byte("services:\n  - name: billing\n    " + tc.service + "\n")}
			}
			project, issue := Inspect(root)
			if issue != nil {
				t.Fatal(issue)
			}
			var pending []types.ChangesetFile
			if tc.frontmatter != "" {
				entry, err := changesets.ParseChangeset("---\n" + tc.frontmatter + "\n---\nReview updates.")
				if err != nil {
					t.Fatal(err)
				}
				pending = []types.ChangesetFile{{Filename: "review.md", Bumps: entry.Bumps, Body: entry.Body}}
			}
			err := CheckRemoval(project, pending, "payments-api")
			if (err != nil) != tc.blocked {
				t.Fatalf("blocked = %t, want %t, error = %v", err != nil, tc.blocked, err)
			}
		})
	}
}

// I1, C09, workspace-discovery.feature — report drift before attempting repair.
func TestVersionDriftAndSync(t *testing.T) {
	const dir = ".contractual/contracts/payments-api/"
	root := driftProject(false, "2.3.0")
	edits, err := PlanSync(root, "payments-api")
	if err != nil {
		t.Fatal(err)
	}
	want := []FieldEdit{{Path: dir + "package.json", Field: "version", From: "2.3.0", To: "2.4.0"}}
	if !reflect.DeepEqual(edits, want) {
		t.Fatalf("expected only npm version repair, got %+v", edits)
	}
}
