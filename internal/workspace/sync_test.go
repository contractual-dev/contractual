// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"reflect"
	"testing"
	"testing/fstest"
)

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

func TestPlanSyncOnlySelectedContract(t *testing.T) {
	const dir = contractsDir + "/payments-api/"
	root := driftProject(true, "2.3.0")
	root[contractsDir+"/orders-api/schema.json"] = &fstest.MapFile{}
	root[contractsDir+"/orders-api/version.json"] = &fstest.MapFile{Data: []byte("invalid")}
	want := []FieldEdit{
		{Path: dir + "package.json", Field: "version", From: "2.3.0", To: "2.4.0"},
		{Path: dir + "openapi.yaml", Field: "info.version", From: "1.0.0", To: "2.4.0"},
	}
	for range 2 {
		edits, err := PlanSync(root, "payments-api")
		if err != nil || !reflect.DeepEqual(edits, want) {
			t.Fatalf("read-only plan = %+v, %v, want %+v", edits, err, want)
		}
	}
	for _, name := range []string{"orders-api", "missing", "../payments-api"} {
		if edits, err := PlanSync(root, name); err == nil || len(edits) != 0 {
			t.Fatalf("planned repair without an authoritative version for %q: %+v, %v", name, edits, err)
		}
	}
}

func TestPlanSyncNoDrift(t *testing.T) {
	if edits, err := PlanSync(driftProject(false, "2.4.0"), "payments-api"); err != nil || len(edits) != 0 {
		t.Fatalf("expected no edits for matching managed versions, got %+v, %v", edits, err)
	}
}
