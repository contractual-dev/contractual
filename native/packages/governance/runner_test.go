// SPDX-License-Identifier: Apache-2.0

package governance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func assertJSON(t *testing.T, actual any, expected string) {
	t.Helper()
	actualJSON, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(actualJSON, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s\nwant %s", actualJSON, expected)
	}
}

// Spectral reports arrays for paths, numeric severity and a code per issue.
// The legacy runner maps both severity 0 and 1 to errors.
func TestParseSpectralLintOutput(t *testing.T) {
	output := `[
		{"path":["paths","/pets","get",0],"message":"Missing description","code":"operation-description","severity":0},
		{"path":["info","title"],"message":"Title style","code":"info-title","severity":1},
		{"path":[],"message":"Informational","code":"info","severity":2},
		{"path":["info","contact"],"message":"Hint","code":"contact","severity":3}
	]`
	assertJSON(t, ParseCustomLintOutput(output), `{
		"contract":"","specPath":"",
		"errors":[
			{"path":"paths,/pets,get,0","message":"Missing description","rule":"operation-description","severity":"error"},
			{"path":"info,title","message":"Title style","rule":"info-title","severity":"error"}
		],
		"warnings":[
			{"path":"","message":"Informational","rule":"info","severity":"warning"},
			{"path":"info,contact","message":"Hint","rule":"contact","severity":"warning"}
		]
	}`)
}

func TestParseCustomLintJSON(t *testing.T) {
	tests := []struct {
		name, output, expected string
	}{
		{
			name: "buckets and aliases",
			output: `{
				"errors":["error string",{"location":"here","text":"warning in errors","ruleId":"R","level":"WARN"}],
				"warnings":[{"instancePath":"/a","msg":"error in warnings","id":7,"severity":"FaTaL"},false],
				"problems":[{"path":null,"pointer":"/p","description":"problem","code":0,"level":-1},{"path":0,"message":false,"rule":[],"severity":"2"}]
			}`,
			expected: `{"contract":"","specPath":"","errors":[
				{"path":"","message":"error string","severity":"error"},
				{"path":"here","message":"warning in errors","rule":"R","severity":"warning"},
				{"path":"/p","message":"problem","severity":"error"}
			],"warnings":[
				{"path":"/a","message":"error in warnings","rule":"7","severity":"error"},
				{"path":"","message":"false","severity":"warning"},
				{"path":"0","message":"false","rule":"","severity":"warning"}
			]}`,
		},
		{
			name:   "primitive and array issues",
			output: `[null,1e-7,1e21,[],{"path":{"key":"value"},"message":[null,"x",["a","b"]],"severity":false}]`,
			expected: `{"contract":"","specPath":"","errors":[
				{"path":"","message":"null","severity":"error"},
				{"path":"","message":"1e-7","severity":"error"},
				{"path":"","message":"1e+21","severity":"error"},
				{"path":"","message":"","severity":"error"}
			],"warnings":[{"path":"[object Object]","message":",x,a,b","severity":"warning"}]}`,
		},
		{
			name:     "unrecognized JSON object",
			output:   `{"errors":"not an array","problems":null}`,
			expected: `{"contract":"","specPath":"","errors":[],"warnings":[]}`,
		},
		{
			name:   "text with markers and blank lines",
			output: "\uFEFF e first\n [ERR] second\r\nW third\n  w ignored prefix\nfile:5: warning fourth\nerror and warning\nnoise\n\n",
			expected: `{"contract":"","specPath":"","errors":[
				{"path":"","message":"e first","severity":"error"},
				{"path":"","message":"[ERR] second","severity":"error"},
				{"path":"","message":"error and warning","severity":"error"}
			],"warnings":[
				{"path":"","message":"W third","severity":"warning"},
				{"path":"","message":"file:5: warning fourth","severity":"warning"}
			]}`,
		},
		{
			name:     "invalid JSON falls back to lines",
			output:   `[{"message":"no errors"}] extra`,
			expected: `{"contract":"","specPath":"","errors":[{"path":"","message":"[{\"message\":\"no errors\"}] extra","severity":"error"}],"warnings":[]}`,
		},
		{
			name:     "empty output",
			output:   " \uFEFF\r\n",
			expected: `{"contract":"","specPath":"","errors":[],"warnings":[]}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertJSON(t, ParseCustomLintOutput(test.output), test.expected)
		})
	}
}

func TestParseOasdiffFixtures(t *testing.T) {
	empty := `{
		"contract":"","changes":[],"summary":{"breaking":0,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"none"
	}`
	endpointRemoved := `{
		"contract":"","changes":[{"path":"/pet/findByTags","severity":"breaking","category":"api-path-removed-without-deprecation","message":"api path removed without deprecation"}],
		"summary":{"breaking":1,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"major"
	}`
	tests := []struct {
		filename, expected string
	}{
		{"no-changes.json", empty},
		{"nonbreaking-endpoint-added.json", empty},
		{"diff-endpoint-removed.json", empty},
		{"breaking-endpoint-removed.json", endpointRemoved},
		{"changelog-endpoint-removed.json", endpointRemoved},
		{"breaking-type-changed.json", `{
			"contract":"",
			"changes":[
				{"path":"/store/order","severity":"breaking","category":"request-property-type-changed","message":"the 'id' request property type/format changed from 'integer'/'int64' to 'string'/'' (media type: application/json)"},
				{"path":"/store/order","severity":"breaking","category":"response-property-type-changed","message":"the 'id' response's property type/format changed from 'integer'/'int64' to 'string'/'' for status '200'"},
				{"path":"/store/order/{orderId}","severity":"breaking","category":"response-property-type-changed","message":"the 'id' response's property type/format changed from 'integer'/'int64' to 'string'/'' for status '200' (media type: application/xml)"},
				{"path":"/store/order/{orderId}","severity":"breaking","category":"response-property-type-changed","message":"the 'id' response's property type/format changed from 'integer'/'int64' to 'string'/'' for status '200' (media type: application/json)"}
			],"summary":{"breaking":4,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"major"
		}`},
	}
	for _, test := range tests {
		t.Run(test.filename, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "tool-outputs", "oasdiff", test.filename))
			if err != nil {
				t.Fatal(err)
			}
			assertJSON(t, ParseCustomDiffOutput(string(data)), test.expected)
		})
	}
}

func TestParseCustomDiffJSON(t *testing.T) {
	tests := []struct {
		name, output, expected string
	}{
		{
			name: "aliases and severity precedence",
			output: `{"items":[
				{"location":"/a","text":"major","id":"A","severity":"MaJoR","level":2,"oldValue":0,"newValue":null,"new":false},
				{"pointer":"/b","description":"minor","code":"B","severity":"","level":"2","oldValue":null,"old":null,"from":null,"to":[]},
				{"path":"/c","message":"patch","category":"C","severity":"patch","breaking":true,"old":1e3,"new":{"n":2}},
				{"severity":"other","level":3,"breaking":true},
				{"severity":false,"level":null,"breaking":true},
				{"breaking":true},
				{"level":"0x3"},
				{"level":true},
				"string",null,[],42
			]}`,
			expected: `{"contract":"","changes":[
				{"path":"/a","severity":"breaking","category":"A","message":"major","oldValue":0,"newValue":false},
				{"path":"/b","severity":"non-breaking","category":"B","message":"minor","oldValue":null,"newValue":[]},
				{"path":"/c","severity":"patch","category":"C","message":"patch","oldValue":1000,"newValue":{"n":2}},
				{"path":"","severity":"unknown","category":"unknown-change","message":""},
				{"path":"","severity":"unknown","category":"unknown-change","message":""},
				{"path":"","severity":"breaking","category":"unknown-change","message":""},
				{"path":"","severity":"breaking","category":"unknown-change","message":""},
				{"path":"","severity":"patch","category":"unknown-change","message":""},
				{"path":"","severity":"unknown","category":"unknown-change","message":"string"},
				{"path":"","severity":"unknown","category":"unknown-change","message":"null"},
				{"path":"","severity":"unknown","category":"unknown-change","message":""},
				{"path":"","severity":"unknown","category":"unknown-change","message":"42"}
			],"summary":{"breaking":3,"nonBreaking":1,"patch":2,"unknown":6},"suggestedBump":"major"}`,
		},
		{
			name:   "nullish arrays and minor bump",
			output: `{"changes":null,"items":null,"differences":[{"severity":"NON-BREAKING"},{"level":1}]}`,
			expected: `{"contract":"","changes":[
				{"path":"","severity":"non-breaking","category":"unknown-change","message":""},
				{"path":"","severity":"patch","category":"unknown-change","message":""}
			],"summary":{"breaking":0,"nonBreaking":1,"patch":1,"unknown":0},"suggestedBump":"minor"}`,
		},
		{
			name:   "patch bump",
			output: `[{"level":1,"oldValue":null,"newValue":null,"old":null,"new":null}]`,
			expected: `{"contract":"","changes":[{"path":"","severity":"patch","category":"unknown-change","message":""}],
			"summary":{"breaking":0,"nonBreaking":0,"patch":1,"unknown":0},"suggestedBump":"patch"}`,
		},
		{
			name:     "first non-null container wins even if not an array",
			output:   `{"changes":{},"items":[{"level":3}]}`,
			expected: `{"contract":"","changes":[],"summary":{"breaking":0,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"none"}`,
		},
		{
			name:   "text and legacy substring classification",
			output: "  added\n Non-breaking\r\n REMOVED thing\n major update\n   \n unknown",
			expected: `{"contract":"","changes":[
				{"path":"","severity":"unknown","category":"unknown-change","message":"added"},
				{"path":"","severity":"breaking","category":"unknown-change","message":"Non-breaking"},
				{"path":"","severity":"breaking","category":"unknown-change","message":"REMOVED thing"},
				{"path":"","severity":"breaking","category":"unknown-change","message":"major update"},
				{"path":"","severity":"unknown","category":"unknown-change","message":"unknown"}
			],"summary":{"breaking":3,"nonBreaking":0,"patch":0,"unknown":2},"suggestedBump":"major"}`,
		},
		{
			name:   "malformed JSON falls back to text",
			output: "[{\n  invalid\n}]",
			expected: `{"contract":"","changes":[
				{"path":"","severity":"unknown","category":"unknown-change","message":"[{"},
				{"path":"","severity":"unknown","category":"unknown-change","message":"invalid"},
				{"path":"","severity":"unknown","category":"unknown-change","message":"}]"}
			],"summary":{"breaking":0,"nonBreaking":0,"patch":0,"unknown":3},"suggestedBump":"none"}`,
		},
		{
			name:     "empty output",
			output:   "",
			expected: `{"contract":"","changes":[],"summary":{"breaking":0,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"none"}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertJSON(t, ParseCustomDiffOutput(test.output), test.expected)
		})
	}
}
