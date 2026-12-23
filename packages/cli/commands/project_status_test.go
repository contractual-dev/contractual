// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli/presentation"
)

func TestProjectStatusUnexpectedOperand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	r := Runtime{Output: presentation.Output{Out: &stdout, Err: &stderr}}
	if r.ProjectStatus("json", []string{"extra"}) == 0 {
		t.Fatal("unexpected operand succeeded")
	}
	var report projectStatusReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.ReportVersion != "1" || report.Success || report.Error == nil || report.Error.Code != "invalid-arguments" {
		t.Fatalf("expected versioned usage error, got %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "extra") || !strings.Contains(report.Error.Message, "extra") {
		t.Fatalf("missing argument diagnostic in %q and %q", stderr.String(), report.Error.Message)
	}
}
