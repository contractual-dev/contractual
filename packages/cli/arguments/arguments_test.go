// SPDX-License-Identifier: Apache-2.0

package arguments_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/packages/cli/arguments"
)

func TestLegacyGlobalAndHelpBehavior(t *testing.T) {
	tests := []struct {
		args    []string
		action  arguments.Action
		command string
		exit    int
	}{
		{nil, arguments.ShowHelp, "", 1},
		{[]string{"contract"}, arguments.ShowHelp, "contract", 1},
		{[]string{"pre"}, arguments.ShowHelp, "pre", 1},
		{[]string{"--version"}, arguments.ShowVersion, "", 0},
		{[]string{"status", "--version"}, arguments.ShowVersion, "", 0},
		{[]string{"init", "-V", "1.2.3", "-y"}, arguments.ShowVersion, "", 0},
		{[]string{"diff", "--help", "--version"}, arguments.ShowVersion, "", 0},
		{[]string{"help"}, arguments.ShowHelp, "", 0},
		{[]string{"help", "diff"}, arguments.ShowHelp, "diff", 0},
		{[]string{"help", "contract", "add"}, arguments.ShowHelp, "contract", 0},
		{[]string{"contract", "help", "add"}, arguments.ShowHelp, "contract add", 0},
		{[]string{"help", "foo"}, arguments.ShowHelp, "", 1},
		{[]string{"contract", "help", "foo"}, arguments.ShowHelp, "contract", 1},
		{[]string{"--help", "status"}, arguments.ShowHelp, "", 0},
		{[]string{"--bad", "--help"}, arguments.ShowHelp, "", 0},
		{[]string{"diff", "--help", "--bad"}, arguments.ShowHelp, "diff", 0},
		{[]string{"dummy", "--help"}, arguments.ShowHelp, "", 0},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			got, err := arguments.Parse(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if got.Action != tc.action || got.Command != tc.command || got.ExitCode != tc.exit {
				t.Errorf("got %+v, want action %v command %q exit %d", got, tc.action, tc.command, tc.exit)
			}
		})
	}
}

func TestLegacyCommandDispatch(t *testing.T) {
	tests := []struct {
		args     []string
		command  string
		options  map[string]string
		operands []string
	}{
		{[]string{"init", "--initial-version", "1.2.3", "-y"}, "init", map[string]string{"format": "text", "initial-version": "1.2.3", "yes": "true"}, nil},
		{[]string{"project", "init", "--dry-run", "--format=json"}, "project init", map[string]string{"dry-run": "true", "format": "json"}, nil},
		{[]string{"contract", "add", "-nfoo", "-p", "spec.yaml", "--provider", "api", "-y"}, "contract add", map[string]string{"format": "text", "name": "foo", "path": "spec.yaml", "provider": "api", "yes": "true"}, nil},
		{[]string{"contract", "list", "foo", "--json"}, "contract list", map[string]string{"json": "true"}, []string{"foo"}},
		{[]string{"lint", "-corders"}, "lint", map[string]string{"contract": "orders", "format": "text"}, nil},
		{[]string{"diff", "--format", "json", "--severity", "patch", "--verbose"}, "diff", map[string]string{"format": "json", "severity": "patch", "verbose": "true"}, nil},
		{[]string{"diff", "--format", "--help"}, "diff", map[string]string{"format": "--help", "severity": "all"}, nil},
		{[]string{"diff", "--format="}, "diff", map[string]string{"format": "", "severity": "all"}, nil},
		{[]string{"breaking"}, "breaking", map[string]string{"format": "text", "fail-on": "breaking"}, nil},
		{[]string{"version", "--no-sync-version", "--json", "-y"}, "version", map[string]string{"no-sync-version": "true", "json": "true", "yes": "true"}, nil},
		{[]string{"pre", "enter", "beta", "extra"}, "pre enter", map[string]string{}, []string{"beta", "extra"}},
		{[]string{"pre", "enter", ""}, "pre enter", map[string]string{}, []string{""}},
		{[]string{"--", "status"}, "status", map[string]string{}, nil},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			got, err := arguments.Parse(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if got.Action != arguments.Execute || got.Command != tc.command || !reflect.DeepEqual(got.Options, tc.options) ||
				!reflect.DeepEqual(got.Operands, tc.operands) {
				t.Errorf("got %+v, want command %q options %+v args %v", got, tc.command, tc.options, tc.operands)
			}
		})
	}
}

func TestLegacyUsageErrors(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"pre", "enter"}, "error: missing required argument 'tag'"},
		{[]string{"no-such-command"}, "error: unknown command 'no-such-command'"},
		{[]string{"dif"}, "error: unknown command 'dif'\n(Did you mean diff?)"},
		{[]string{"diff", "--bad"}, "error: unknown option '--bad'"},
		{[]string{"diff", "--formt", "json"}, "error: unknown option '--formt'\n(Did you mean --format?)"},
		{[]string{"diff", "--format"}, "error: option '--format <format>' argument missing"},
		{[]string{"diff", "--help", "--format"}, "error: option '--format <format>' argument missing"},
		{[]string{"diff", "-c"}, "error: option '-c, --contract <name>' argument missing"},
		{[]string{"--format", "json", "diff"}, "error: unknown option '--format'"},
		{[]string{"foo", "--bad"}, "error: unknown command 'foo'"},
		{[]string{"contract", "foo", "--bad"}, "error: unknown command 'foo'"},
		{[]string{"diff", "--verbose=false"}, "error: unknown option '--verbose=false'"},
		{[]string{"--help=a"}, "error: unknown option '--help=a'\n(Did you mean --help?)"},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			_, err := arguments.Parse(tc.args)
			if err == nil || err.Error() != tc.want {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestHelpText(t *testing.T) {
	for _, command := range []string{"", "init", "contract", "contract add", "contract list", "lint", "diff", "breaking", "changeset", "version", "pre", "pre enter", "pre exit", "pre status", "status"} {
		help := arguments.Help(command)
		if !strings.HasPrefix(help, "Usage: contractual") || !strings.Contains(help, "-h, --help") || !strings.HasSuffix(help, "\n") {
			t.Errorf("invalid help for %q: %q", command, help)
		}
	}
}
