// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

func TestSharedSchemaTypeChangesByDirection(t *testing.T) {
	// Both uses resolve the same component. A server can accept more input
	// types or return fewer output types without breaking existing clients.
	const spec = `openapi: 3.1.0
info: {title: Pets, version: 1.0.0}
paths:
  /pets:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Pet'}
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Pet'}
components:
  schemas:
    Pet:
      type: object
      required: [id]
      properties:
        id: {type: %s}
`
	writeSpec := func(idType string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "pets.yaml")
		if err := os.WriteFile(path, fmt.Appendf(nil, spec, idType), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	narrow := writeSpec("integer")
	wide := writeSpec("[integer, string]")

	for _, tc := range []struct {
		category          types.ChangeType
		oldSpec, newSpec  string
		request, response types.ChangeSeverity
	}{
		{types.ChangeTypeTypeWidened, narrow, wide, types.SeverityNonBreaking, types.SeverityBreaking},
		{types.ChangeTypeTypeNarrowed, wide, narrow, types.SeverityBreaking, types.SeverityNonBreaking},
	} {
		t.Run(string(tc.category), func(t *testing.T) {
			got, err := DiffOpenAPI(tc.oldSpec, tc.newSpec)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]types.ChangeSeverity{
				"/paths/~1pets/post/requestBody/content/application~1json/schema/properties/id/type":   tc.request,
				"/paths/~1pets/post/responses/200/content/application~1json/schema/properties/id/type": tc.response,
			}
			if len(got.Changes) != len(want) {
				t.Fatalf("want one change per use of Pet, got %+v", got.Changes)
			}
			for _, change := range got.Changes {
				severity, ok := want[change.Path]
				if !ok || change.Severity != severity || change.Category != string(tc.category) {
					t.Errorf("unexpected change %+v, want %s at %v", change, tc.category, want)
				}
				delete(want, change.Path)
			}
			if got.Summary != (types.DiffSummary{Breaking: 1, NonBreaking: 1}) || got.SuggestedBump != types.SuggestedBumpMajor {
				t.Errorf("want one breaking and one non-breaking change with a major bump, got %+v", got)
			}
		})
	}
}

func TestTypeChangesWithinOneOfAreConservative(t *testing.T) {
	// With a second branch accepting strings, accepting strings in the first
	// branch as well can invalidate a request. Removing overlap can introduce
	// a new response that old clients reject.
	for _, tc := range []struct {
		direction types.SchemaDirection
		category  types.ChangeType
	}{
		{types.SchemaDirectionInput, types.ChangeTypeTypeWidened},
		{types.SchemaDirectionOutput, types.ChangeTypeTypeNarrowed},
	} {
		change := types.RawChange{
			Path:            "/schema/oneOf/0/type",
			Type:            tc.category,
			SchemaDirection: types.Some(tc.direction),
		}
		if got := classifyOpenAPIChange(change, nil, false, false, true, true); got != types.SeverityBreaking {
			t.Errorf("%s %s in oneOf: got %s, want breaking", tc.direction, tc.category, got)
		}
	}
}
