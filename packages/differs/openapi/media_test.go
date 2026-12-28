// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
)

// Use the same order schema on either side of the POST to isolate direction.
func ordersDocument(t *testing.T, input bool, content string) *core.Object {
	t.Helper()
	body := ""
	if content != "" {
		body = `,"content":{` + content + `}`
	}
	request, response := "", body
	if input {
		response = ""
		if body != "" {
			request = `"requestBody":{"required":false` + body + `},`
		}
	}
	doc := fmt.Sprintf(`{"openapi":"3.1.0","info":{"title":"Orders","version":"1.0.0"},
	"paths":{"/orders":{"post":{%s"responses":{"201":{"description":"Order created"%s},
	"400":{"description":"Invalid order"}}}}}}`, request, response)
	return mustObject(t, parse(t, []byte(doc)))
}

func TestOrdersRepresentations(t *testing.T) {
	const order = `{"schema":{"type":"object","required":["id","items"],"properties":{"id":{"type":"string"},"items":{"type":"array","items":{"type":"string"}}}}}`
	const json = `"application/json":` + order
	const xml = `"application/xml":` + order
	const vendor = `"application/vnd.orders+json":` + order
	const both = json + "," + vendor
	const route = "/paths/~1orders/post/"
	const jsonKey = "/content/application~1json"
	const emptyMap = " " // keep an authored, empty content object
	const vendorRequired = "/content/application~1vnd.orders+json/schema/required"
	relaxed := json + "," + strings.Replace(vendor, `["id","items"]`, `["id"]`, 1)
	for _, input := range []bool{true, false} {
		prefix, widen, narrow := route+"responses/201", "major", "minor"
		if input {
			prefix, widen, narrow = route+"requestBody", "minor", "major"
		}
		t.Run(prefix, func(t *testing.T) {
			for _, tc := range []struct{ name, old, next, bump, suffix string }{
				{"remove sole representation", json, "", "major", jsonKey},
				{"remove JSON from content map", json, emptyMap, "major", jsonKey},
				{"offer first choice", "", json, "minor", jsonKey},
				{"escape media key", json, json + `,"application/x~order":{}`, "minor", "/content/application~1x~0order"},
				{"offer additional choice", json, both, "minor", "/content/application~1vnd.orders+json"},
				{"withdraw JSON only", both, vendor, "major", jsonKey},
				{"loosen secondary bound", json + `,"text/plain":{"schema":{"type":"string","minLength":2}}`, json + `,"text/plain":{"schema":{"type":"string"}}`, widen, "/content/text~1plain/schema/minLength"},
				{"tighten secondary bound", json + `,"text/plain":{"schema":{"type":"string"}}`, json + `,"text/plain":{"schema":{"type":"string","minLength":2}}`, narrow, "/content/text~1plain/schema/minLength"},
				{"relax secondary", both, relaxed, widen, vendorRequired},
				{"tighten secondary", relaxed, both, narrow, vendorRequired},
				{"reorder distinct schemas", xml + `,"text/plain":{"schema":{"type":"string"}}`, `"text/plain":{"schema":{"type":"string"}},` + xml, "none", ""},
				{"identical", both, both, "none", ""},
			} {
				t.Run(tc.name, func(t *testing.T) {
					got := DiffOpenAPIObjects(ordersDocument(t, input, tc.old), ordersDocument(t, input, tc.next))
					want := prefix + tc.suffix
					if input && (tc.old == "" || tc.next == "") {
						want = prefix // the entire requestBody changed
					}
					if string(got.SuggestedBump) != tc.bump || (tc.bump == "none" && len(got.Changes) != 0) || (tc.bump != "none" && (len(got.Changes) != 1 || got.Changes[0].Path != want)) {
						t.Fatalf("want %s at %s, got %+v", tc.bump, want, got)
					}
				})
			}
			got := DiffOpenAPIObjects(ordersDocument(t, input, json), ordersDocument(t, input, xml))
			if got.SuggestedBump != "major" || got.Summary != (types.DiffSummary{Breaking: 1, NonBreaking: 1}) || len(got.Changes) != 2 ||
				got.Changes[0].Path != prefix+jsonKey || got.Changes[0].Category != "media-type-removed" || got.Changes[0].Severity != "breaking" ||
				got.Changes[1].Path != prefix+"/content/application~1xml" || got.Changes[1].Category != "media-type-added" || got.Changes[1].Severity != "non-breaking" {
				t.Fatalf("expected separate JSON loss and XML addition, got %+v", got)
			}
		})
	}
}

func TestOrdersMediaSchemaBoundaries(t *testing.T) {
	const media = `"application/json":`
	const constrained = `{"schema":{"type":"string"}}`
	const empty = `{"schema":{}}`
	const anyValue = `{"schema":true}`
	const noValues = `{"schema":false}`
	const absent = `{}`
	for _, tc := range []struct{ name, old, next, request, response string }{
		{"drop schema", constrained, absent, "minor", "major"},
		{"add schema", absent, constrained, "major", "minor"},
		{"make explicit", absent, empty, "patch", "patch"},
		{"clear constraints", constrained, empty, "minor", "major"},
		{"reject all", empty, noValues, "major", "minor"},
		{"allow any", noValues, anyValue, "minor", "major"},
		{"constrain true", anyValue, constrained, "major", "minor"},
		{"replace false", noValues, constrained, "minor", "major"},
		{"remove false", noValues, absent, "minor", "major"},
		{"keep false", noValues, noValues, "none", "none"},
		{"keep absent", absent, absent, "none", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, input := range []bool{true, false} {
				want, segment := tc.response, "responses/201"
				if input {
					want, segment = tc.request, "requestBody"
				}
				got := DiffOpenAPIObjects(ordersDocument(t, input, media+tc.old), ordersDocument(t, input, media+tc.next))
				path := "/paths/~1orders/post/" + segment + "/content/application~1json/schema"
				if string(got.SuggestedBump) != want || (want == "none" && len(got.Changes) != 0) || (want != "none" && (len(got.Changes) != 1 || got.Changes[0].Path != path)) {
					t.Errorf("want %s at %s, got %+v", want, path, got)
				}
			}
		})
	}
}

func TestOrdersMediaRequestBodyRequirement(t *testing.T) {
	const media = `"application/json":{"schema":{}}`
	absent := ordersDocument(t, true, "")
	optional := ordersDocument(t, true, media)
	required := ordersDocument(t, true, media)
	body := object(object(object(object(required.Get("paths")).Get("/orders")).Get("post")).Get("requestBody"))
	body.Set("required", true)
	for _, tc := range []struct {
		old, next *core.Object
		want      types.SuggestedBump
		suffix    string
	}{
		{absent, required, "major", ""},
		{optional, required, "major", "/required"},
		{required, optional, "minor", "/required"},
	} {
		got := DiffOpenAPIObjects(tc.old, tc.next)
		if got.SuggestedBump != tc.want || len(got.Changes) != 1 || got.Changes[0].Path != "/paths/~1orders/post/requestBody"+tc.suffix {
			t.Errorf("want %s for body requirement, got %+v", tc.want, got)
		}
	}
}

func TestOrdersMediaContainsBounds(t *testing.T) {
	// [0,1] matches twice at minimum 0 but only once at minimum 1.
	// With the cap, a tighter predicate can admit a previously invalid
	// response and the reverse edit can reject a valid request.
	for _, tc := range []struct {
		name      string
		input     bool
		old, next int
		cap       string
		want      types.SuggestedBump
	}{
		{"capped request", true, 1, 0, `,"maxContains":1`, "major"},
		{"capped response", false, 0, 1, `,"maxContains":1`, "major"},
		{"uncapped request", true, 1, 0, "", "minor"},
		{"uncapped response", false, 0, 1, "", "minor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := func(minimum int) *core.Object {
				return ordersDocument(t, tc.input, fmt.Sprintf(`"application/json":{"schema":{"type":"array","contains":{"type":"integer","minimum":%d}%s}}`, minimum, tc.cap))
			}
			got := DiffOpenAPIObjects(doc(tc.old), doc(tc.next))
			if got.SuggestedBump != tc.want || len(got.Changes) != 1 || !strings.HasSuffix(got.Changes[0].Path, "/schema/contains/minimum") {
				t.Fatalf("want %s at contains/minimum, got %+v", tc.want, got)
			}
		})
	}
}
