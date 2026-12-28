// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
)

func parseSchema(t *testing.T, source string) any {
	t.Helper()
	schema, err := core.ParseJSON([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func issueLines(issues []types.LintIssue) []string {
	lines := make([]string, 0, len(issues))
	for _, issue := range issues {
		lines = append(lines, issue.Path+" | "+issue.Rule.Or("")+" | "+string(issue.Severity)+" | "+issue.Message)
	}
	return lines
}

func assertIssues(t *testing.T, actual []types.LintIssue, expected string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(expected), "\n")
	if expected == "" {
		lines = []string{}
	}
	if got := issueLines(actual); !slices.Equal(got, lines) {
		t.Fatalf("diagnostics:\n%s\nwant:\n%s", strings.Join(got, "\n"), expected)
	}
}

func TestStyleOrderAndMessages(t *testing.T) {
	schema := parseSchema(t, `{
		"properties":{
			"z":{"type":"array","minItems":10,"maxItems":1},
			"10":{"type":"string","enum":["ten"]},
			"2":{"type":"null","const":null},
			"a/b~c":{"type":"number","minimum":2,"maximum":1,"exclusiveMinimum":1,"exclusiveMaximum":1,"$schema":"x"}
		},
		"patternProperties":{"! /?é":{"type":"string","format":"foo"}},
		"additionalProperties":{"required":[]},
		"propertyNames":{"if":{},"then":false},
		"items":[{"enum":[{"z":"<","a":null,"2":true}]},false],
		"prefixItems":[{"type":"array","minContains":null,"contains":false,"maxContains":0}],
		"contains":{"type":"string","minimum":null},
		"if":{"then":{},"else":{}},
		"then":{"items":true,"additionalItems":null},
		"else":{"allOf":[],"anyOf":[],"oneOf":[]},
		"allOf":[{"type":"object","properties":{"a":true},"required":["b","b","a","c","c"]}],
		"anyOf":[{"type":"array","minItems":3,"maxItems":2}],
		"oneOf":[{"type":"object","minProperties":3,"maxProperties":2}],
		"not":{"type":"string","minLength":2,"maxLength":1},
		"$defs":{"definition":{"type":"string","enum":[]}}
	}`)
	assertIssues(t, RunLintRules(schema, nil, nil), `
/ | missing-schema | warning | No $schema declared. Consider adding "$schema": "https://json-schema.org/draft/2020-12/schema"
/ | missing-title | warning | Root schema has no title. Consider adding one for documentation.
/ | missing-description | warning | Root schema has no description. Consider adding one for documentation.
//properties/2 | const-with-type | warning | 'type' is redundant when 'const' value already determines the type
//properties/10 | enum-to-const | warning | An 'enum' with a single value can be expressed as 'const'. Use: "const": "ten"
//properties/10 | enum-with-type | warning | 'type' is redundant when 'enum' values already constrain the type
//properties/z | invalid-items-range | error | 'maxItems' (1) is less than 'minItems' (10)
//properties/a/b~c | schema-not-at-root | warning | $schema without $id in non-root location. $schema should only appear at resource roots.
//properties/a/b~c | invalid-numeric-range | error | 'maximum' (1) is less than 'minimum' (2)
//properties/a/b~c | invalid-numeric-range | error | 'exclusiveMaximum' (1) is not greater than 'exclusiveMinimum' (1)
//additionalProperties | empty-required | warning | Empty 'required' array can be removed
//patternProperties/!%20%2F%3F%C3%A9 | unknown-format | warning | Unknown format 'foo'. Custom formats may not be validated by all implementations.
//propertyNames | if-without-then-else | warning | 'if' without 'then' or 'else' has no effect and can be removed
//items/0 | enum-to-const | warning | An 'enum' with a single value can be expressed as 'const'. Use: "const": {"2":true,"z":"<","a":null}
//prefixItems/0 | contains-required | warning | 'minContains' without 'contains' has no effect
//prefixItems/0 | contains-required | warning | 'maxContains' without 'contains' has no effect
//contains | type-incompatible-keywords | warning | 'minimum' applies to type 'number' but schema declares type 'string'
//contains | type-incompatible-keywords | warning | 'minimum' applies to type 'integer' but schema declares type 'string'
//if | then-else-without-if | warning | 'then' without 'if' has no effect and can be removed
//if | then-else-without-if | warning | 'else' without 'if' has no effect and can be removed
//then | additional-items-redundant | warning | 'additionalItems' is ignored when 'items' is a schema (not a tuple). Remove 'additionalItems' or use tuple validation.
//else | empty-allof-anyof-oneof | warning | Empty 'allOf' array is redundant
//else | empty-allof-anyof-oneof | error | Empty 'anyOf' array will never validate
//else | empty-allof-anyof-oneof | error | Empty 'oneOf' array will never validate
//allOf/0 | required-undefined-property | warning | Required property 'b' is not defined in 'properties'
//allOf/0 | required-undefined-property | warning | Required property 'b' is not defined in 'properties'
//allOf/0 | required-undefined-property | warning | Required property 'c' is not defined in 'properties'
//allOf/0 | required-undefined-property | warning | Required property 'c' is not defined in 'properties'
//allOf/0 | duplicate-required | warning | Duplicate entries in 'required': b, c
//anyOf/0 | invalid-items-range | error | 'maxItems' (2) is less than 'minItems' (3)
//oneOf/0 | invalid-properties-range | error | 'maxProperties' (2) is less than 'minProperties' (3)
//not | invalid-length-range | error | 'maxLength' (1) is less than 'minLength' (2)
//$defs/definition | empty-enum | error | Empty 'enum' array will never validate any value
`)
}

func TestRuleRegistryAndFiltering(t *testing.T) {
	expected := strings.Fields("missing-schema schema-not-at-root missing-title missing-description enum-to-const enum-with-type const-with-type if-without-then-else then-else-without-if additional-items-redundant contains-required type-incompatible-keywords invalid-numeric-range invalid-length-range invalid-items-range invalid-properties-range unknown-format empty-enum empty-required empty-allof-anyof-oneof required-undefined-property duplicate-required")
	if !slices.Equal(expected, GetAvailableRules()) {
		t.Fatalf("registry order = %v", GetAvailableRules())
	}
	for _, rule := range LintRules {
		description, ok := GetRuleDescription(rule.ID)
		if !ok || description == "" || description != rule.Description || (rule.Severity != warning && rule.Severity != failure) {
			t.Errorf("invalid rule metadata: %+v", rule)
		}
	}
	if _, ok := GetRuleDescription("unknown"); ok {
		t.Error("unknown rule should have no description")
	}

	schema := parseSchema(t, `{"type":"string","enum":["only"],"minLength":2,"maxLength":1}`)
	enabled := map[string]struct{}{"enum-to-const": {}, "enum-with-type": {}}
	disabled := map[string]struct{}{"enum-with-type": {}}
	assertIssues(t, RunLintRules(schema, enabled, disabled), `
/ | enum-to-const | warning | An 'enum' with a single value can be expressed as 'const'. Use: "const": "only"
`)
	assertIssues(t, RunLintRules(schema, map[string]struct{}{}, nil), "")
}

func TestMetaDiagnosticsAndPartition(t *testing.T) {
	schema := parseSchema(t, `{"type":"objekt","required":["a","a"],"properties":{"a/b~c":{"type":123}},"minLength":-1,"anyOf":[],"enum":[]}`)
	result, err := LintJsonSchemaObject(schema, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertIssues(t, result.Errors, `
/minLength | meta:minimum | error | minimum: must be >= 0
/required | meta:uniqueItems | error | uniqueItems: must NOT have duplicate items (items ## 1 and 0 are identical)
/properties/a~1b~0c/type | meta:enum | error | enum: must be equal to one of the allowed values
/properties/a~1b~0c/type | meta:type | error | type: must be array
/properties/a~1b~0c/type | meta:anyOf | error | anyOf: must match a schema in anyOf
/enum | meta:minItems | error | minItems: must NOT have fewer than 1 items
/type | meta:enum | error | enum: must be equal to one of the allowed values
/type | meta:type | error | type: must be array
/type | meta:anyOf | error | anyOf: must match a schema in anyOf
/anyOf | meta:minItems | error | minItems: must NOT have fewer than 1 items
/ | empty-enum | error | Empty 'enum' array will never validate any value
/ | empty-allof-anyof-oneof | error | Empty 'anyOf' array will never validate
`)
	skippedMeta, err := LintJsonSchemaObject(schema, types.LintOptions{"skipMetaValidation": true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(issueLines(skippedMeta.Errors), issueLines(result.Errors[len(result.Errors)-2:])) {
		t.Fatalf("skipped meta produced %+v", skippedMeta.Errors)
	}
	skippedStyle, err := LintJsonSchemaObject(schema, types.LintOptions{"skipStyleRules": true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(issueLines(skippedStyle.Errors), issueLines(result.Errors[:len(result.Errors)-2])) || len(skippedStyle.Warnings) != 0 {
		t.Fatalf("skipped style produced %+v", skippedStyle)
	}
}

func TestMetaBoundary(t *testing.T) {
	for _, raw := range []string{
		`false`, `true`, `{}`,
		`{"$schema":"http://json-schema.org/draft-07/schema#" }`,
		`{"$schema":"http://json-schema.org/schema#"}`,
		`{"pattern":"["}`,
		`{"pattern":"^(?=.*[A-Z]).+$"}`,
		`{"pattern":"^(a)\\1$"}`,
		`{"$id":"invalid uri with spaces","$ref":"#/$defs/missing"}`,
		`{"$ref":"https://invalid.example/schema"}`,
		`{"$ref":"#"}`,
		`{"writeOnly":9,"patternProperties":{"[":true},"properties":{"next":{"$ref":"#"}}}`,
	} {
		t.Run(raw, func(t *testing.T) {
			result, err := LintJsonSchemaObject(parseSchema(t, raw), types.LintOptions{"skipStyleRules": true})
			if err != nil || len(result.Errors) != 0 {
				t.Fatalf("result %+v, error %v", result, err)
			}
		})
	}
	for _, uri := range []string{
		"http://json-schema.org/draft-04/schema#",
		"http://json-schema.org/draft-06/schema#",
		"https://json-schema.org/draft-07/schema#",
		"https://json-schema.org/draft/2019-09/schema",
		"https://json-schema.org/draft/2020-12/schema",
		"https://invalid.example/schema",
	} {
		t.Run(uri, func(t *testing.T) {
			schema := core.NewObject(core.Member{Key: "$schema", Value: uri})
			_, err := LintJsonSchemaObject(schema, nil)
			if err == nil || err.Error() != "no schema with key or ref \""+uri+"\"" {
				t.Fatalf("error = %v", err)
			}
		})
	}
	if _, err := LintJsonSchemaObject(nil, nil); err == nil || err.Error() != "Cannot read properties of null (reading '$schema')" {
		t.Fatalf("null schema: %v", err)
	}
	if _, err := LintJsonSchemaObject(parseSchema(t, `{"$schema":null}`), nil); err == nil || err.Error() != "$schema must be a string" {
		t.Fatalf("null $schema: %v", err)
	}
}

func TestDraftURIRecognition(t *testing.T) {
	tests := []struct {
		uri     string
		unknown bool
	}{
		{"http://json-schema.org/draft-04/schema#", false},
		{"https://json-schema.org/draft-06/schema#", false},
		{"https://json-schema.org/draft-07/schema#", false},
		{"https://json-schema.org/draft/2019-09/schema", false},
		{"https://json-schema.org/draft/2020-12/schema", false},
		{"https://json-schema.org.evil.test/draft-07/schema", true},
		{"https://evil-json-schema.org/draft-07/schema", true},
		{"https://evil.test/json-schema.org/draft-07/schema", true},
		{"https://evil.test/?draft-07=json-schema.org", true},
		{"https://json-schema.org@evil.test/draft-07/schema", true},
		{"https://json-schema.org/unknown/schema", true},
		{"https://json-schema.org/draft-07/schema/extra", true},
		{"ftp://json-schema.org/draft-07/schema", true},
		{"not-a-url", true},
		{"https://JSON-SCHEMA.ORG:443/draft-07/./schema?query#fragment", false},
		{"https://json-schema.org/draft-07%2Fschema", true},
		{"https://json-schema.org./draft-07/schema", true},
	}
	options := types.LintOptions{"skipMetaValidation": true, "skipStyleRules": true}
	for _, tc := range tests {
		t.Run(tc.uri, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "schema.json")
			if err := os.WriteFile(path, []byte(`{"$schema":"`+tc.uri+`","type":"object"}`), 0600); err != nil {
				t.Fatal(err)
			}
			result, err := LintJsonSchema(path, options)
			if err != nil {
				t.Fatal(err)
			}
			if tc.unknown {
				assertIssues(t, result.Warnings, "/$schema | unknown-draft | warning | Unknown schema draft: "+tc.uri+". Validation may be incomplete.")
			} else {
				assertIssues(t, result.Warnings, "")
			}
			schema := core.NewObject(core.Member{Key: "$schema", Value: tc.uri})
			direct, err := LintJsonSchemaObject(schema, options)
			if err != nil || len(direct.Warnings) != 0 {
				t.Fatalf("object entry point: %+v, %v", direct, err)
			}
		})
	}
}

func TestFileFixtures(t *testing.T) {
	files, err := filepath.Glob("../../../../tests/fixtures/json-schema/*.json")
	if err != nil || len(files) != 11 {
		t.Fatalf("fixture files %v: %v", files, err)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			result, err := LintJsonSchema(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			assertIssues(t, result.Errors, "")
			assertIssues(t, result.Warnings, `
//properties/status | enum-with-type | warning | 'type' is redundant when 'enum' values already constrain the type
//properties/currency | unknown-format | warning | Unknown format 'iso-4217'. Custom formats may not be validated by all implementations.
`)
			if result.Contract != "" || result.SpecPath != path {
				t.Fatalf("wrong result context: %+v", result)
			}
		})
	}
}

func TestFileParseFailures(t *testing.T) {
	tests := map[string]string{
		`{"type":`:       "Unexpected end of JSON input",
		"not json":       "Unexpected token 'o', \"not json\" is not valid JSON",
		`{"a":"\u12x4"}`: "Bad Unicode escape in JSON at position 10 (line 1 column 11)",
		`"\u12`:          "Bad Unicode escape in JSON at position 5 (line 1 column 6)",
		"{not json}":     "Expected property name or '}' in JSON at position 1 (line 1 column 2)",
		`{"a": 1,}`:      "Expected double-quoted property name in JSON at position 8 (line 1 column 9)",
		`{"a":1`:         "Expected ',' or '}' after property value in JSON at position 6 (line 1 column 7)",
		"":               "Unexpected end of JSON input",
		`"abc`:           "Unterminated string in JSON at position 4 (line 1 column 5)",
		"null true":      "Unexpected non-whitespace character after JSON at position 5 (line 1 column 6)",
	}
	for input, expected := range tests {
		t.Run(input, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "schema.json")
			if err := os.WriteFile(path, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			result, err := LintJsonSchema(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			assertIssues(t, result.Errors, "/ | parse-error | error | Failed to read or parse schema: "+expected)
		})
	}
	path := filepath.Join(t.TempDir(), "missing.json")
	result, err := LintJsonSchema(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertIssues(t, result.Errors, "/ | parse-error | error | Failed to read or parse schema: ENOENT: no such file or directory, open '"+path+"'")
}

func TestMalformedStyleException(t *testing.T) {
	schema := parseSchema(t, `{"required":{},"properties":{}}`)
	if _, err := LintJsonSchemaObject(schema, nil); err == nil || err.Error() != "schema.required is not iterable" {
		t.Fatalf("malformed required: %v", err)
	}
	result, err := LintJsonSchemaObject(schema, types.LintOptions{"disabledRules": []string{"required-undefined-property"}})
	if err != nil || len(result.Errors) != 1 {
		t.Fatalf("disabled malformed style rule: %+v, %v", result, err)
	}
}

func TestMetaAllErrors(t *testing.T) {
	schema := parseSchema(t, `{"type":[1,1,"x","x"],"required":[1,1,"x","x"],"enum":[1,1,2,2],"minLength":-1.1}`)
	result, err := LintJsonSchemaObject(schema, types.LintOptions{"skipStyleRules": true})
	if err != nil {
		t.Fatal(err)
	}
	assertIssues(t, result.Errors, `
/minLength | meta:type | error | type: must be integer
/minLength | meta:minimum | error | minimum: must be >= 0
/required/0 | meta:type | error | type: must be string
/required/1 | meta:type | error | type: must be string
/required | meta:uniqueItems | error | uniqueItems: must NOT have duplicate items (items ## 3 and 2 are identical)
/enum | meta:uniqueItems | error | uniqueItems: must NOT have duplicate items (items ## 2 and 3 are identical)
/type | meta:enum | error | enum: must be equal to one of the allowed values
/type/0 | meta:enum | error | enum: must be equal to one of the allowed values
/type/1 | meta:enum | error | enum: must be equal to one of the allowed values
/type/2 | meta:enum | error | enum: must be equal to one of the allowed values
/type/3 | meta:enum | error | enum: must be equal to one of the allowed values
/type | meta:uniqueItems | error | uniqueItems: must NOT have duplicate items (items ## 2 and 3 are identical)
/type | meta:anyOf | error | anyOf: must match a schema in anyOf
`)

	// AJV also accepts JSON pointers into its registered meta-schema.
	for _, uri := range []string{
		"http://json-schema.org/draft-07/schema#/properties/type",
		"http://json-schema.org/draft-07/schema#/properties/%74ype",
		"http://json-schema.org/schema#/properties/type",
	} {
		schema := core.NewObject(core.Member{Key: "$schema", Value: uri})
		result, err := LintJsonSchemaObject(schema, types.LintOptions{"skipStyleRules": true})
		if err != nil {
			t.Fatal(err)
		}
		assertIssues(t, result.Errors, `
/ | meta:enum | error | enum: must be equal to one of the allowed values
/ | meta:type | error | type: must be array
/ | meta:anyOf | error | anyOf: must match a schema in anyOf
`)
	}
}

func TestQuotedSchemaDiagnostics(t *testing.T) {
	schema := parseSchema(t, `{"type":"un'known\nkind","minLength":1,"properties":{},"required":["item's\tname"]}`)
	enabled := map[string]struct{}{"type-incompatible-keywords": {}, "required-undefined-property": {}}
	assertIssues(t, RunLintRules(schema, enabled, nil), `
/ | type-incompatible-keywords | warning | 'minLength' applies to type 'string' but schema declares type "un'known\nkind"
/ | type-incompatible-keywords | warning | 'properties' applies to type 'object' but schema declares type "un'known\nkind"
/ | type-incompatible-keywords | warning | 'required' applies to type 'object' but schema declares type "un'known\nkind"
/ | required-undefined-property | warning | Required property "item's\tname" is not defined in 'properties'`)
}

func TestRangeDiagnosticsRequireNumbers(t *testing.T) {
	const rule = "invalid-numeric-range"
	enabled := map[string]struct{}{rule: {}}
	for _, maximum := range []string{`"1'\n2"`, `"1"`, `null`, `["1"]`} {
		schema := parseSchema(t, `{"minimum":2,"maximum":`+maximum+`,"exclusiveMinimum":2,"exclusiveMaximum":`+maximum+`}`)
		assertIssues(t, RunLintRules(schema, enabled, nil), "")
	}
	schema := parseSchema(t, `{"minimum":0,"maximum":-0.5,"exclusiveMinimum":1,"exclusiveMaximum":1e-7}`)
	assertIssues(t, RunLintRules(schema, enabled, nil), `
/ | invalid-numeric-range | error | 'maximum' (-0.5) is less than 'minimum' (0)
/ | invalid-numeric-range | error | 'exclusiveMaximum' (1e-7) is not greater than 'exclusiveMinimum' (1)`)
}
