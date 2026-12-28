// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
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

func TestContainsTypeDirection(t *testing.T) {
	// [1, "x"] has two matches for [integer, string] and one for integer.
	// With maxContains: 1, narrowing admits a new response while widening
	// rejects a previously valid request.
	const narrow = `"integer"`
	const wide = `["integer","string"]`
	const request = `"requestBody":%s,"responses":{"204":{"description":"OK"}}`
	const response = `"responses":{"200":%s}`
	const capped = `,"maxContains":1`
	for _, tc := range []struct {
		name, operation, old, next, limit string
		category                          types.ChangeType
		severity                          types.ChangeSeverity
		bump                              types.SuggestedBump
	}{
		{"capped request", request, narrow, wide, capped, types.ChangeTypeTypeWidened, types.SeverityBreaking, types.SuggestedBumpMajor},
		{"capped response", response, wide, narrow, capped, types.ChangeTypeTypeNarrowed, types.SeverityBreaking, types.SuggestedBumpMajor},
		{"uncapped request", request, narrow, wide, "", types.ChangeTypeTypeWidened, types.SeverityNonBreaking, types.SuggestedBumpMinor},
		{"uncapped response", response, wide, narrow, "", types.ChangeTypeTypeNarrowed, types.SeverityNonBreaking, types.SuggestedBumpMinor},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := func(kind string) *core.Object {
				body := fmt.Sprintf(`{"description":"Pets","content":{"application/json":{"schema":{"type":"array","contains":{"type":%s}%s}}}}`, kind, tc.limit)
				doc := fmt.Appendf(nil, `{"openapi":"3.1.0","info":{"title":"Pets","version":"1.0.0"},"paths":{"/pets":{"post":{%s}}}}`, fmt.Sprintf(tc.operation, body))
				return mustObject(t, parse(t, doc))
			}
			got := DiffOpenAPIObjects(spec(tc.old), spec(tc.next))
			if len(got.Changes) != 1 || got.Changes[0].Category != string(tc.category) ||
				got.Changes[0].Severity != tc.severity || got.SuggestedBump != tc.bump {
				t.Errorf("want %s %s (%s), got %+v", tc.severity, tc.category, tc.bump, got)
			}
		})
	}
}
