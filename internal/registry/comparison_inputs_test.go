// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/differs/jsonschema"
)

const before = `{}`
const after = `{"propertyNames":{"pattern":"x"}}`

// I5, registry-classification.feature. Confirm this input exercises a real
// unknown classification despite having no suggested version bump.
func TestUnknownStructuralInput(t *testing.T) {
	old, err := core.ParseJSON([]byte(before))
	if err != nil {
		t.Fatal(err)
	}
	next, err := core.ParseJSON([]byte(after))
	if err != nil {
		t.Fatal(err)
	}
	diff := jsonschema.DiffJSONSchemaObjects(old, next)
	if diff.SuggestedBump != "none" || diff.Summary.Unknown != 1 || len(diff.Changes) != 1 || diff.Changes[0].Severity != "unknown" {
		t.Fatalf("expected an unknown analysis, got %+v", diff)
	}
}
