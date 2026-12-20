// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/types"
	"go.yaml.in/yaml/v3"
)

func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// This uses the precise input and expectations from
// packages/changesets/versioning/spec-updater.malformed-yaml.test.ts.
func TestUpdateSpecVersionMalformedYAML(t *testing.T) {
	malformed := `info:
  title: Example SDK
  version: 3.2.0
paths:
  /x:
    get:
      parameters:
        - description: 'The agent extracts structured data from individual pages
          on the site. Ideal for tracking pricing and catalog changes.

          '
          name: agent
`
	t.Run("syncs info.version in place despite parse errors", func(t *testing.T) {
		path := writeTestFile(t, "public.yaml", malformed)
		var warnings []string
		changed, err := UpdateSpecVersion(path, "9.9.9", types.ContractTypeOpenAPI,
			func(warning string) { warnings = append(warnings, warning) })
		if err != nil || !changed {
			t.Fatalf("changed=%v, err=%v", changed, err)
		}
		after := readTestFile(t, path)
		expected := strings.Replace(malformed, "version: 3.2.0", `version: "9.9.9"`, 1)
		if after != expected || !strings.Contains(after, "on the site. Ideal for tracking pricing") {
			t.Fatalf("malformed region modified: %s", after)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(after), &doc); err != nil {
			t.Fatal(err)
		}
		if version := nodeAt(documentRoot(&doc), []string{"info", "version"}); version == nil || version.Value != "9.9.9" {
			t.Fatalf("version not synchronized: %v", version)
		}
		wantWarning := fmt.Sprintf("Spec %q has YAML parse issues (e.g. MISSING_CHAR at line 8); synced \"info.version\" via in-place edit. Consider fixing the spec.", path)
		if len(warnings) != 1 || warnings[0] != wantWarning {
			t.Fatalf("warnings=%q, want %q", warnings, wantWarning)
		}
	})
	t.Run("works the normal way on a clean spec", func(t *testing.T) {
		path := writeTestFile(t, "clean.yaml", "info:\n  title: X\n  version: 1.0.0\n")
		changed, err := UpdateSpecVersion(path, "2.0.0", types.ContractTypeOpenAPI)
		if err != nil || !changed || readTestFile(t, path) != "info:\n  title: X\n  version: 2.0.0\n" {
			t.Fatalf("changed=%v, err=%v", changed, err)
		}
	})
	t.Run("keeps a numeric-looking version a string", func(t *testing.T) {
		path := writeTestFile(t, "numeric.yaml", "info:\n  title: X\n  version: 3.0.0\n")
		if _, err := UpdateSpecVersion(path, "1.0", types.ContractTypeOpenAPI); err != nil {
			t.Fatal(err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(readTestFile(t, path)), &doc); err != nil {
			t.Fatal(err)
		}
		node := nodeAt(documentRoot(&doc), []string{"info", "version"})
		if node == nil || node.Value != "1.0" || node.Tag != "!!str" {
			t.Fatalf("version must be a string: %v", node)
		}
	})
}

func TestSpecVersionYAMLParity(t *testing.T) {
	cases := []struct {
		name, input, want, version, warning, errorMessage string
		kind                                              types.ContractType
	}{
		{
			name: "comments and flow", kind: types.ContractTypeOpenAPI, version: "9.9.9",
			input: "# top\ninfo: # info\n  z: null\n  version: '1.0.0' # keep\n  title: X\n  y: \"quoted\"\n  seq: [a, b]\n  description: |-\n    one\n    two\n",
			want:  "# top\ninfo:\n  # info\n  z: null\n  version: '9.9.9' # keep\n  title: X\n  y: \"quoted\"\n  seq: [ a, b ]\n  description: |-\n    one\n    two\n",
		},
		{
			name: "missing parent", kind: types.ContractTypeOpenAPI, version: "9.9.9",
			input: "openapi: 3.1.0\npaths: {}\n",
			want:  "openapi: 3.1.0\npaths: {}\ninfo:\n  version: 9.9.9\n",
		},
		{
			name: "null parent", kind: types.ContractTypeOpenAPI, version: "9.9.9",
			input: "info: null\n", want: "info: null\n",
			errorMessage: "Expected YAML collection at info. Remaining path: version",
		},
		{
			name: "duplicate version", kind: types.ContractTypeOpenAPI, version: "9.9.9",
			input:   "info:\n  version: 1.0.0\n  version: 2.0.0\n",
			want:    "info:\n  version: \"9.9.9\"\n  version: 2.0.0\n",
			warning: "DUPLICATE_KEY at line 3",
		},
		{
			name: "missing in malformed document", kind: types.ContractTypeOpenAPI, version: "9.9.9",
			input:   "info:\n  title: X\npaths:\n  /broken: [\n",
			want:    "info:\n  title: X\npaths:\n  /broken: [\n",
			warning: "Skipped version sync",
		},
		{
			name: "ODCS version", kind: types.ContractTypeODCS, version: "1.2.3",
			input: "kind: DataContract\nversion: '0.0.0'\nname: Orders\n",
			want:  "kind: DataContract\nversion: '1.2.3'\nname: Orders\n",
		},
		{
			name: "AsyncAPI version", kind: types.ContractTypeAsyncAPI, version: "1.2.3",
			input: "asyncapi: 3.0.0\ninfo:\n  title: X\n",
			want:  "asyncapi: 3.0.0\ninfo:\n  title: X\n  version: 1.2.3\n",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := writeTestFile(t, "spec.yaml", test.input)
			var warnings []string
			_, err := UpdateSpecVersion(path, test.version, test.kind,
				func(warning string) { warnings = append(warnings, warning) })
			actualError := ""
			if err != nil {
				actualError = err.Error()
			}
			if actualError != test.errorMessage {
				t.Fatalf("error=%q, want %q", actualError, test.errorMessage)
			}
			if actual := readTestFile(t, path); actual != test.want {
				t.Fatalf("output=%q\nwant=%q", actual, test.want)
			}
			if test.warning == "" && len(warnings) != 0 || test.warning != "" && (len(warnings) != 1 || !strings.Contains(warnings[0], test.warning)) {
				t.Fatalf("unexpected warnings: %q", warnings)
			}
		})
	}
}

func TestSpecVersionOriginalOpenAPIFixtures(t *testing.T) {
	// SHA-256 of each untouched fixture after the legacy TS updateSpecVersion
	// call with 9.9.9. Compare exact output bytes without modifying fixtures.
	cases := map[string]string{
		"circular-refs-base.yaml":                     "2682453ecc84b6a41dce31c689ec3e70dfcd580a588271659dfe7f81b8a9e4f8",
		"circular-refs-breaking.yaml":                 "1687611feba3682e27c46709f94b5ab6c29aae80009e004ce7aaf7af67aa6429",
		"petstore-31-base.yaml":                       "a836d739d9d6a4c0c03bb3359c7fb500d3cefce249b683addbea4f4cf3791957",
		"petstore-31-breaking-endpoint-removed.yaml":  "6d4cac1b0374ea63b08f98d794eb808bf51d30c7a35cf176a9f6cdf3ad404778",
		"petstore-31-breaking-required-param.yaml":    "71c50538c61285aae657c52a879b36dcbbdebf72b0a38dc70ac6d2be98e35475",
		"petstore-31-breaking-type-narrowed.yaml":     "0c31326c70c297ac6ca550e18c828b721090aee039995e357c6793fa0d5ee8ce",
		"petstore-31-description-changed.yaml":        "39b24675a3e2c7a19e6e8ffa9b5e5f405c6f63174c60ae1d857b37fd5fc9d759",
		"petstore-31-nonbreaking-optional-param.yaml": "31a62cb33e28a6f44e48e4de4f4d24496a87fb5a7dd4fe61b860b88fe738df05",
		"petstore-31-nonbreaking-type-widened.yaml":   "60fb430b67dea619681f58966f551a74c8932396516b394e259b1c91482f2270",
		"petstore-base.yaml":                          "c9f5ed48970a08761483a9af38ff1394eb2ba2b6a50c3b0f0cd23d6d84641996",
		"petstore-breaking-endpoint-removed.yaml":     "0c81a9920907ab98b94ec259bedbd44e1c2ce23c2b0dc3439480731329202a8a",
		"petstore-breaking-type-changed.yaml":         "600c4b0fc66c158945e534950b30a3bf152b77c2ba6bf5b93d9db5a2cd8e8a29",
		"petstore-identical.yaml":                     "c9f5ed48970a08761483a9af38ff1394eb2ba2b6a50c3b0f0cd23d6d84641996",
		"petstore-nonbreaking-description.yaml":       "ed516055a2d3b6917244f2f222b7581db20ea5955174b591e7fe0634fb80efbb",
		"petstore-nonbreaking-endpoint-added.yaml":    "efc1a565a97a972d424f8b2c128c6f452d55d180133fde028ff13c3153926f59",
		"request-goals-optional.yaml":                 "4f1f0b9b86d615b5b73a8fc2dc55f54f4211e4ebbc5c78eaff5bc5b30d604220",
		"required-properties-base.yaml":               "fe88dec153535a4053617a61fb2f928bf50f4a06b70130441f233279f4ff7592",
		"response-goals-optional.yaml":                "3a03516d90e9ab4f8a7e20eeeedd0ac6017bcb076d51a13a999a9437bb2885c5",
	}
	for name, expected := range cases {
		t.Run(name, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "openapi", name))
			if err != nil {
				t.Fatal(err)
			}
			path := writeTestFile(t, name, string(content))
			changed, err := UpdateSpecVersion(path, "9.9.9", types.ContractTypeOpenAPI, func(message string) { t.Errorf("unexpected warning: %s", message) })
			if err != nil || !changed {
				t.Fatalf("changed=%v, err=%v", changed, err)
			}
			if hash := fmt.Sprintf("%x", sha256.Sum256([]byte(readTestFile(t, path)))); hash != expected {
				t.Fatalf("fixture output hash=%s, expected %s", hash, expected)
			}
		})
	}
}

func TestSpecVersionJSON(t *testing.T) {
	path := writeTestFile(t, "spec.JSON", "{\n\t\"z\": {\"note\": \"<x>&\"},\n\t\"info\": {\"title\": \"A\", \"version\": \"1.0.0\"},\n\t\"a\": [1.0, true, null]\n}\n")
	changed, err := UpdateSpecVersion(path, "2.0.0", types.ContractTypeOpenAPI)
	if err != nil || !changed {
		t.Fatalf("changed=%v, err=%v", changed, err)
	}
	want := "{\n \"z\": {\n  \"note\": \"<x>&\"\n },\n \"info\": {\n  \"title\": \"A\",\n  \"version\": \"2.0.0\"\n },\n \"a\": [\n  1,\n  true,\n  null\n ]\n}\n"
	if actual := readTestFile(t, path); actual != want {
		t.Fatalf("output=%q\nwant=%q", actual, want)
	}
	changed, err = UpdateSpecVersion(path, "3.0.0", types.ContractTypeJSONSchema)
	if err != nil || changed || readTestFile(t, path) != want {
		t.Fatalf("json-schema was modified: changed=%v, err=%v", changed, err)
	}
}
