// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"slices"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli/arguments"
)

func TestReleaseRejectsExplicitEmptyOrFlagSelectorsBeforeReadingHistory(t *testing.T) {
	for _, action := range []string{"publish", "plan"} {
		for _, targets := range [][]string{
			{""}, {"   "}, {"", "--format", "json"}, {"--format=json", ""},
			{"--", ""}, {"--", "--format=json"}, {"--format=json", "--", "--help"},
		} {
			args := append([]string{"release", action}, targets...)
			inv, err := arguments.Parse(args)
			if err != nil || inv.Action != arguments.Execute || len(inv.Operands) != 1 {
				t.Fatalf("selector lost in %q: %+v %v", args, inv, err)
			}
			report, err := releaseCommand(t.Context(), t.TempDir(), ReleaseOptions{Command: inv.Command, Operands: inv.Operands, Format: inv.String("format")})
			if report != nil || err == nil || !strings.Contains(err.Error(), "target") {
				t.Fatalf("unsafe selector in %q reached release discovery: %v %v", args, report, err)
			}
		}
		for _, invalid := range [][]string{{"--"}, {"--format", "json", "--"}, {"--format="}, {"--unknown"}} {
			args := append([]string{"release", action}, invalid...)
			if _, err := arguments.Parse(args); err == nil {
				t.Errorf("expected %q to be rejected", args)
			}
		}
		for _, flags := range [][]string{nil, {"--format", "json"}} {
			args := append([]string{"release", action}, flags...)
			inv, err := arguments.Parse(args)
			if err != nil || inv.Action != arguments.Execute || len(inv.Operands) != 0 {
				t.Errorf("intentional discovery rejected for %q: %+v %v", args, inv, err)
			}
		}
	}
}

func TestGroupedCommandsPreserveEndOfOptions(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		operands []string
		format   string
	}{
		{[]string{"release", "publish", "--format", "json", "--", "target"}, []string{"target"}, "json"},
		{[]string{"release", "--", "publish", "--format=json"}, []string{"--format=json"}, "text"},
		{[]string{"--", "release", "publish", "--format=json"}, []string{"--format=json"}, "text"},
		{[]string{"contract", "lint", "--", "--fail-on-warn"}, []string{"--fail-on-warn"}, "text"},
		{[]string{"release", "verify", "--", "--help"}, []string{"--help"}, "text"},
		{[]string{"package", "export", "--", "--output", "file"}, []string{"--output", "file"}, "text"},
		{[]string{"contract", "diff", "orders", "--", "--format=json"}, []string{"orders", "--format=json"}, "text"},
		{[]string{"registry", "list", "--format=json"}, nil, "json"},
		{[]string{"diff", "--format", "json", "--", "--help"}, []string{"--help"}, "json"},
	} {
		inv, err := arguments.Parse(tc.args)
		if err != nil || inv.Action != arguments.Execute || !slices.Equal(inv.Operands, tc.operands) || inv.String("format") != tc.format {
			t.Errorf("incorrect handling of %q: %+v %v", tc.args, inv, err)
		}
	}
}
