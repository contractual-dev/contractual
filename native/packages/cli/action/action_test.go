// SPDX-License-Identifier: Apache-2.0

package action

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/native/packages/cli/commands"
	"github.com/contractual-dev/contractual/native/packages/cli/presentation"
	"github.com/contractual-dev/contractual/native/packages/types"
)

func run(t *testing.T, root, operation, input string) (int, string, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	code := Run([]string{operation}, commands.Runtime{
		Cwd: root, Input: strings.NewReader(input),
		Output: presentation.Output{Out: &out, Err: &stderr},
	})
	return code, out.String(), stderr.String()
}

func put(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestActionLifecycle(t *testing.T) {
	root := t.TempDir()
	put(t, root, "contractual.yaml", "contracts:\n  - name: order\n    type: json-schema\n    path: order.json\n    lint: false\n    breaking: false\n")
	put(t, root, "order.json", `{"type":"object"}`)
	put(t, root, ".contractual/snapshots/order.json", `{"type":"object"}`)
	put(t, root, ".contractual/versions.json", `{"order":{"version":"1.0.0","released":"2026-01-01T00:00:00Z"}}`)
	put(t, root, ".contractual/changesets/patch.md", "---\norder: patch\n---\n\n## order\n\nImprove orders.\n")

	code, stdout, stderr := run(t, root, "inspect", "")
	var info inspection
	if code != 0 || json.Unmarshal([]byte(stdout), &info) != nil || len(info.Changesets) != 1 || info.Snapshots["order"] == "" || info.SnapshotError != "" {
		t.Fatalf("inspect: code %d stdout %s stderr %s", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, root, "check", "")
	if code != 0 || strings.TrimSpace(stdout) != `{"lintResults":[],"diffResults":[]}` {
		t.Fatalf("check: code %d stdout %s stderr %s", code, stdout, stderr)
	}
	code, stdout, stderr = run(t, root, "version", `{"preReleaseTag":"rc","syncVersion":false}`)
	var version versionResult
	if code != 0 || json.Unmarshal([]byte(stdout), &version) != nil || len(version.Bumps) != 1 || version.Bumps[0].NewVersion != "1.0.1-rc.0" || version.Bumps[0].Changes != "Improve orders." || len(version.ConsumedChangesets) != 1 || version.ConsumedChangesets[0] != "patch.md" {
		t.Fatalf("version: code %d stdout %s stderr %s", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".contractual", "changesets", "patch.md")); !os.IsNotExist(err) {
		t.Fatalf("changeset was not consumed: %v", err)
	}
}

func TestActionChangesetRequest(t *testing.T) {
	root := t.TempDir()
	request := `{"results":[{"contract":"order","changes":[{"path":"/type","severity":"breaking","category":"type","message":"Changed type"}],"summary":{"breaking":1,"nonBreaking":0,"patch":0,"unknown":0},"suggestedBump":"major"}]}`
	code, stdout, stderr := run(t, root, "changeset", request)
	var generated struct{ Filename, Content string }
	if code != 0 || json.Unmarshal([]byte(stdout), &generated) != nil || !strings.HasSuffix(generated.Filename, ".md") || !strings.Contains(generated.Content, `"order": major`) {
		t.Fatalf("changeset: code %d stdout %s stderr %s", code, stdout, stderr)
	}
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 0 {
		t.Fatalf("changeset request wrote project files: %v %v", files, err)
	}
}

func TestActionRejectsMalformedRequest(t *testing.T) {
	for _, test := range []struct{ operation, input string }{
		{"version", `{}`}, {"version", `{"syncVersion":null}`}, {"version", `{"syncVersion":true} {}`},
		{"version", `{"syncVersion":true,"unexpected":1}`}, {"changeset", `null`},
		{"changeset", `{"results":[]}`}, {"unknown", ""},
	} {
		code, stdout, stderr := run(t, t.TempDir(), test.operation, test.input)
		if code == 0 || stdout != "" || stderr == "" {
			t.Errorf("%s %s: code %d stdout %s stderr %s", test.operation, test.input, code, stdout, stderr)
		}
	}
}

func TestActionCheckReturnsLintIssuesWithoutOperationalError(t *testing.T) {
	root := t.TempDir()
	put(t, root, "contractual.yaml", "contracts:\n  - name: order\n    type: asyncapi\n    path: order.json\n    breaking: false\n")
	put(t, root, "order.json", `{}`)
	put(t, root, ".contractual/versions.json", `{}`)
	code, stdout, stderr := run(t, root, "check", "")
	var result checkResult
	if code != 0 || json.Unmarshal([]byte(stdout), &result) != nil || len(result.LintResults) != 1 || len(result.LintResults[0].Errors) != 1 || result.LintResults[0].Errors[0].Severity != types.LintSeverityError {
		t.Fatalf("check: code %d stdout %s stderr %s", code, stdout, stderr)
	}
}
