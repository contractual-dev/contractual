// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/contractual-dev/contractual/packages/types"
)

func writeTestFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestConfigInheritance(t *testing.T) {
	path, err := filepath.Abs("../../../../tests/fixtures/openapi/required-properties-base.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	writeTestFile(t, "base.yaml", `extends: [minimal]
rules:
  operation-summary: error
  info-license: warn
`)
	writeTestFile(t, "redocly.yaml", `extends: [./base.yaml]
rules:
  info-license: {severity: error, message: spike-license}
  operation-operationId: off
  security-defined: {severity: error, exceptions: [{path: /agents, methods: [POST]}]}
  operation-4xx-response: {severity: warn, excludedMethods: [POST]}
oas3_1Rules:
  operation-summary: off
`)
	actual, err := Lint(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantErrors := types.Array[types.LintIssue]{{Path: "#/info", Message: "spike-license", Rule: types.Some("info-license"), Severity: types.LintSeverityError}}
	wantWarnings := types.Array[types.LintIssue]{{Path: "#/openapi", Message: "Servers must be present.", Rule: types.Some("no-empty-servers"), Severity: types.LintSeverityWarning}}
	if !reflect.DeepEqual(actual.Errors, wantErrors) || !reflect.DeepEqual(actual.Warnings, wantWarnings) {
		t.Fatalf("unexpected diagnostics: %s", jsonString(actual))
	}
}

const orderSpec = `openapi: 3.1.0
info: {title: Ordered, version: "1.0.0"}
paths:
  /z:
    post:
      responses:
        default: {description: default}
  /a:
    get:
      summary: ""
      operationId: ""
      security: []
      responses:
        4XX: {description: problem}
components:
  schemas:
    Z: {type: string}
    A: {type: string}
`

func TestConfigDiscoveryIgnoreAndAlias(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	initial, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.Errors) != 4 || len(initial.Warnings) != 7 {
		t.Fatalf("unexpected baseline: %s", jsonString(initial))
	}
	writeTestFile(t, ".redocly.yaml", "extends: [spec]\n")
	hidden, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(initial, hidden) {
		t.Fatal("dotfile unexpectedly affected lint")
	}
	writeTestFile(t, "redocly.yaml", `extends: [recommended]
apis:
  sample:
    root: ./spec.yaml
    rules:
      security-defined: off
`)
	writeTestFile(t, ".redocly.lint-ignore.yaml", `spec.yaml:
  security-defined:
    - "#/paths/~1z/post"
`)
	configured, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(initial, configured) {
		t.Fatalf("ignore or unselected alias changed findings: %s", jsonString(configured))
	}
}

func TestUnsupportedConfigFailsExplicitly(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	for _, c := range []struct{ config, contains string }{
		{"plugins: [./plugin.mjs]\n", "plugins"},
		{"rules: {custom/check: error}\n", "custom/check"},
		{"extends: [myplugin/preset]\n", "myplugin/preset"},
	} {
		writeTestFile(t, "redocly.yaml", c.config)
		result, err := Lint("spec.yaml", nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Errors) != 1 || result.Errors[0].Rule.Or("") != "parse-error" || !strings.Contains(result.Errors[0].Message, c.contains) {
			t.Fatalf("unexpected error: %s", jsonString(result))
		}
	}
}

func TestWorkspaceReferencePreservesEmptyKeys(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "redocly.yaml"), "rules: {no-duplicated-enum-values: warn}\n")
	writeTestFile(t, filepath.Join(dir, "external.json"), `{
		"": {"type":"string","enum":["empty","empty"]},
		"definitions": {
			"": {"child":{"type":"string","enum":["target","target"]}},
			"child":{"type":"string","enum":["sibling","sibling"]}
		}
	}`)
	for _, tc := range []struct{ fragment, value string }{
		{"/definitions//child", "target"},
		{"/definitions/child", "sibling"},
		{"/", "empty"},
	} {
		spec := filepath.Join(dir, "openapi.yaml")
		writeTestFile(t, spec, `openapi: 3.1.0
info: {title: Payments, version: 1.0.0}
paths: {}
components:
  schemas:
    Payment: {$ref: './external.json#`+tc.fragment+`'}
`)
		result, err := LintWorkspace(dir, spec)
		if err != nil || len(result.Errors) != 0 || len(result.Warnings) != 1 {
			t.Errorf("fragment %q: %+v, %v", tc.fragment, result, err)
			continue
		}
		warning := result.Warnings[0]
		if warning.Source != "external.json" || warning.Path != tc.fragment+"/enum/1" || !strings.Contains(warning.Message, "'"+tc.value+"'") {
			t.Errorf("fragment %q: wrong diagnostic %+v", tc.fragment, warning)
		}
	}
}

func TestReferenceDiagnostics(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error, no-unused-components: warn}\n")
	writeTestFile(t, "schema.yaml", `type: object
properties:
  parent:
    $ref: "#/"
  missing:
    $ref: "#/does-not-exist"
`)
	writeTestFile(t, "spec.yaml", `openapi: 3.1.0
info: {title: Reference test, version: "1"}
paths: {}
components:
  schemas:
    Used: {$ref: ./schema.yaml}
    Missing: {$ref: ./does-not-exist.yaml}
`)
	result, err := Lint("spec.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 2 {
		t.Fatalf("unexpected reference diagnostics %s", jsonString(result))
	}
	if issue := result.Errors[0]; issue.Path != "#/properties/missing" || issue.Message != "Can't resolve $ref" {
		t.Errorf("unexpected missing local target: %s", jsonString(issue))
	}
	if issue := result.Errors[1]; issue.Path != "#/components/schemas/Missing" || !strings.Contains(issue.Message, "ENOENT") {
		t.Errorf("unexpected missing source: %s", jsonString(issue))
	}
}

func TestConfigLocalExtendsAndEmptySettings(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	for _, content := range []string{"", "null\n", "extends: [missing.yaml]\n"} {
		writeTestFile(t, "redocly.yaml", content)
		result, err := Lint("spec.yaml", nil)
		if err != nil || len(result.Errors) != 0 || len(result.Warnings) != 0 {
			t.Fatalf("expected empty rule settings: %s %v", jsonString(result), err)
		}
	}
	writeTestFile(t, "base.yaml", "rules: {info-license: warn}\n")
	writeTestFile(t, "redocly.yaml", "extends: [base.yaml]\n")
	result, err := Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 0 || len(result.Warnings) != 1 || result.Warnings[0].Rule.Or("") != "info-license" {
		t.Fatalf("unexpected relative config result: %s %v", jsonString(result), err)
	}
}

func TestExampleReferenceSetting(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", `openapi: 3.1.0
info: {title: Spec, version: "1"}
components:
  schemas:
    X:
      example: {$ref: "#/missing"}
    Y:
      examples: [{$ref: "#/missing"}]
`)
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error}\n")
	result, err := Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 1 || result.Errors[0].Path != "#/components/schemas/X/example" {
		t.Fatalf("unexpected example ref findings: %s %v", jsonString(result), err)
	}
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error}\nresolve: {doNotResolveExamples: true}\n")
	result, err = Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 0 {
		t.Fatalf("unexpected example ref findings: %s %v", jsonString(result), err)
	}
}

func TestParseErrorCompatibility(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "redocly.yaml", "rules: {no-unresolved-refs: error}\n")
	abs, err := filepath.Abs("spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ content, message string }{
		{"", "Document must be JSON object, got undefined"},
		{"[]", "Document must be JSON object, got object"},
		{"hello", "Document must be JSON object, got string"},
		{"3", "Document must be JSON object, got number"},
		{"true", "Document must be JSON object, got boolean"},
		{"openapi: 3.0", "Invalid OpenAPI version: should be a string but got \"number\""},
		{"openapi: [\n", "deficient indentation in " + fmt.Sprintf("%q", abs) + " (2:1)"},
		{"a: 1\na: 2\n", "duplicated mapping key in " + fmt.Sprintf("%q", abs) + " (2:1)"},
		{"openapi: 3.1.0\ninfo:\n  title: X\n    title: Y\n", "bad indentation of a mapping entry in " + fmt.Sprintf("%q", abs) + " (4:10)"},
		{"openapi: 3.1.0\ncomponents: {schemas: {A: {$ref: '#/components/schemas/A'}}}", "Self-referencing circular pointer"},
	} {
		writeTestFile(t, "spec.yaml", c.content)
		result, err := Lint("spec.yaml", nil)
		if err != nil || len(result.Errors) != 1 || result.Errors[0].Rule.Or("") != "parse-error" || result.Errors[0].Message != c.message {
			t.Fatalf("unexpected parse result for %q: %s %v, want %s", c.content, jsonString(result), err, c.message)
		}
	}
	writeTestFile(t, "bad.yaml", "type: [\n")
	badPath, err := filepath.Abs("bad.yaml")
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, "spec.yaml", "openapi: 3.1.0\ncomponents: {schemas: {A: {$ref: './bad.yaml'}}}")
	result, err := Lint("spec.yaml", nil)
	message := fmt.Sprintf("deficient indentation in %q (2:1)", badPath)
	if err != nil || len(result.Errors) != 2 || result.Errors[0].Path != "" || result.Errors[0].Message != "Failed to parse: "+message || result.Errors[1].Path != "#/components/schemas/A" || result.Errors[1].Message != "Can't resolve $ref: "+message {
		t.Fatalf("unexpected external parse result: %s %v", jsonString(result), err)
	}
}

func TestAllPreset(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "redocly.yaml", "extends: [all]\n")
	for _, version := range []string{"3.0.3", "3.1.0"} {
		writeTestFile(t, "spec.yaml", `openapi: `+version+`
info:
  title: Spec
  version: "1.0"
  license: {name: MIT, url: "https://license.invalid"}
  contact: {name: Owner}
servers: [{url: "https://api.invalid"}]
paths: {}
security: []
`)
		result, err := Lint("spec.yaml", nil)
		if err != nil || len(result.Errors) != 0 || len(result.Warnings) != 0 {
			t.Fatalf("unexpected all-preset result for %s: %s %v", version, jsonString(result), err)
		}
	}
}

func TestNestedConfigMergePrecedence(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	writeTestFile(t, "a.yaml", "extends: [recommended]\nrules: {info-license: error}\n")
	writeTestFile(t, "b.yaml", "extends: [a.yaml]\noas3_1Rules: {info-license: off}\n")
	for _, c := range []struct{ config, expected string }{
		{"extends: [b.yaml]\n", "error"},
		{"extends: [a.yaml]\noas3_1Rules: {info-license: off}\n", "off"},
		{"rules: {info-license: error}\noas3_1Rules: {info-license: off}\n", "off"},
		{"extends: []\nrules: {info-license: error}\noas3_1Rules: {info-license: off}\n", "error"},
	} {
		writeTestFile(t, "redocly.yaml", c.config)
		conf, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if got := conf.forDraft("3.1")["info-license"].Severity; got != c.expected {
			t.Fatalf("config %q got %q, want %q", c.config, got, c.expected)
		}
	}
}

func TestRemoteConfigInheritance(t *testing.T) {
	t.Chdir(t.TempDir())
	var mu sync.Mutex
	var requests []string
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		if os.IsPermission(err) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			t.Skipf("loopback listener blocked by sandbox: %v", err)
		}
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		if r.Header.Get("X-Lint-Root") != "root-token" || r.Header.Get("X-Inherited") != "" {
			http.Error(w, "unexpected resolver headers", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/yaml")
		switch r.URL.Path {
		case "/cfg/nested/child.yaml":
			fmt.Fprint(w, "extends: [../base.yaml]\nrules: {info-license: error}\n")
		case "/cfg/base.yaml":
			fmt.Fprintf(w, `extends: [./missing.yaml]
rules:
  info-license: {severity: warn, message: "remote {{message}}"}
  no-unresolved-refs: error
resolve:
  doNotResolveExamples: true
  http:
    headers:
      - name: X-Inherited
        matches: '%s/**'
        value: inherited
`, "http://"+r.Host)
		case "/cfg/plugin.yaml":
			fmt.Fprint(w, "plugins: [./plugin.mjs]\n")
		case "/spec/schema.yaml":
			fmt.Fprint(w, "type: string\n")
		default:
			http.NotFound(w, r)
		}
	}))
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	base := server.URL
	t.Setenv("CONTRACTUAL_TEST_LINT_HEADER", "root-token")
	writeTestFile(t, "redocly.yaml", fmt.Sprintf(`extends: [%s/cfg/nested/child.yaml, %s/cfg/nested/child.yaml]
resolve:
  http:
    headers:
      - name: X-Lint-Root
        matches: '%s/**'
        envVariable: CONTRACTUAL_TEST_LINT_HEADER
`, base, base, base))
	writeTestFile(t, "spec.yaml", fmt.Sprintf(`openapi: 3.1.0
info: {title: Spec, version: "1"}
paths: {}
components:
  schemas:
    Local: {example: {$ref: "#/missing"}}
    Remote: {$ref: "%s/spec/schema.yaml"}
`, base))
	result, err := Lint("spec.yaml", nil)
	want := types.Array[types.LintIssue]{
		{Path: "#/info", Rule: types.Some("info-license"), Message: "remote Info object should contain `license` field.", Severity: types.LintSeverityError},
		{Path: "#/components/schemas/Local/example", Rule: types.Some("no-unresolved-refs"), Message: "Can't resolve $ref", Severity: types.LintSeverityError},
	}
	if err != nil || !reflect.DeepEqual(result.Errors, want) || len(result.Warnings) != 0 {
		t.Fatalf("unexpected remote-config findings: %s %v", jsonString(result), err)
	}
	mu.Lock()
	gotRequests := append([]string(nil), requests...)
	mu.Unlock()
	wantRequests := []string{"/cfg/nested/child.yaml", "/cfg/base.yaml", "/cfg/missing.yaml", "/spec/schema.yaml"}
	if !reflect.DeepEqual(gotRequests, wantRequests) {
		t.Fatalf("remote configuration fetched more than once or wrong order: %v", gotRequests)
	}
	writeTestFile(t, "redocly.yaml", fmt.Sprintf(`extends: [%s/cfg/plugin.yaml]
resolve:
  http:
    headers:
      - name: X-Lint-Root
        matches: '%s/**'
        value: root-token
`, base, base))
	result, err = Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 1 || result.Errors[0].Rule.Or("") != "parse-error" || !strings.Contains(result.Errors[0].Message, "plugins") {
		t.Fatalf("expected remote plugin rejection: %s %v", jsonString(result), err)
	}
}

func TestExplicitDraftRuleEnablement(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "redocly.yaml", `rules:
  nullable-type-sibling: error
  no-mixed-number-range-constraints: error
`)
	for _, version := range []string{"3.0.3", "3.1.0"} {
		writeTestFile(t, "spec.yaml", `openapi: `+version+`
info: {title: Spec, version: "1"}
paths: {}
components:
  schemas:
    N: {nullable: true}
    M: {type: number, maximum: 10, exclusiveMaximum: 4}
`)
		result, err := Lint("spec.yaml", nil)
		want := types.Array[types.LintIssue]{
			{Path: "#/components/schemas/N/nullable", Rule: types.Some("nullable-type-sibling"), Message: "The `type` field must be defined when the `nullable` field is used.", Severity: types.LintSeverityError},
			{Path: "#/components/schemas/M/exclusiveMaximum", Rule: types.Some("no-mixed-number-range-constraints"), Message: "Schema should not have both `maximum` and `exclusiveMaximum`. Use one or the other.", Severity: types.LintSeverityError},
		}
		if err != nil || !reflect.DeepEqual(result.Errors, want) || len(result.Warnings) != 0 {
			t.Fatalf("unexpected draft rule findings for %s: %s %v", version, jsonString(result), err)
		}
	}
}

func TestAliasExtendsRemainUnselected(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestFile(t, "spec.yaml", orderSpec)
	writeTestFile(t, "alias.yaml", "rules: {info-license: off}\n")
	writeTestFile(t, "redocly.yaml", `rules: {info-license: error}
apis:
  sample:
    root: ./spec.yaml
    extends: [alias.yaml]
`)
	result, err := Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 1 || result.Errors[0].Rule.Or("") != "info-license" {
		t.Fatalf("an unselected API alias changed root lint rules: %s %v", jsonString(result), err)
	}
	writeTestFile(t, "alias.yaml", "plugins: [./plugin.mjs]\n")
	result, err = Lint("spec.yaml", nil)
	if err != nil || len(result.Errors) != 1 || result.Errors[0].Rule.Or("") != "parse-error" || !strings.Contains(result.Errors[0].Message, "plugins") {
		t.Fatalf("expected an actionable alias plugin rejection: %s %v", jsonString(result), err)
	}
}
