// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/contractual-dev/contractual/native/packages/types"
)

func TestPreReleaseLifecycle(t *testing.T) {
	p := newVersionProject(t)
	p.check(p.runtime().PreStatus(), 0,
		"Not in pre-release mode.\nRun `contractual pre enter <tag>` to enter pre-release mode.\n", "")
	p.check(p.runtime().PreExit(), 0, "Not in pre-release mode.\n", "")
	p.check(p.runtime().PreEnter("1beta"), 1, "",
		"Failed to enter pre-release mode: Invalid pre-release tag: 1beta. Must start with letter, contain only letters, numbers, and hyphens.\n")
	p.absent(".contractual/pre.json")
	p.check(p.runtime().PreEnter("beta"), 0,
		"✓ Entered pre-release mode: beta\n\nCreated:\n  + .contractual/pre.json\n\nNext versions will use beta identifier (e.g., 2.0.0-beta.0)\nRun `contractual version` to apply changesets with pre-release versions.\n", "")
	var state types.PreReleaseState
	if err := json.Unmarshal([]byte(p.read(".contractual/pre.json")), &state); err != nil {
		t.Fatal(err)
	}
	if state.Tag != "beta" || state.InitialVersions["api"] != "1.0.0" || state.InitialVersions["orders"] != "2.0.0" {
		t.Fatalf("unexpected pre-release state: %+v", state)
	}
	enteredAt, err := time.Parse(time.RFC3339Nano, state.EnteredAt)
	if err != nil {
		t.Fatal(err)
	}
	date := enteredAt.Local().Format("1/2/2006, 3:04:05 PM")
	p.check(p.runtime().PreEnter("rc"), 1,
		"Already in pre-release mode: beta\nRun `contractual pre exit` to leave pre-release mode first.\n", "")

	for i, want := range []string{"1.1.0-beta.0", "1.1.0-beta.1"} {
		p.write(".contractual/changesets/change.md", "---\napi: minor\n---\n## api\n- Beta update\n")
		if exit := p.runtime().Version(VersionOptions{Yes: true, SyncVersion: true}); exit != 0 {
			t.Fatalf("version iteration %d: exit %d: %s", i, exit, p.err.String())
		}
		if p.versions()["api"].Version != want ||
			!strings.Contains(p.read("api.yaml"), "version: "+want) ||
			p.read("api.yaml") != p.read(".contractual/snapshots/api.yaml") {
			t.Fatalf("unexpected pre-release version at iteration %d", i)
		}
		if !strings.Contains(p.out.String(), "Pre-release mode: beta\n") {
			t.Fatalf("missing pre-release notice: %s", p.out.String())
		}
		p.absent(".contractual/changesets/change.md")
	}

	p.check(p.runtime().PreStatus(), 0,
		"Pre-release Status\n\n  Tag:       beta\n  Since:     "+date+
			"\n\nVersion changes since entering pre-release:\n  api: 1.0.0 → 1.1.0-beta.1\n\n"+
			"Commands:\n  contractual version    Apply changesets with pre-release versions\n  contractual pre exit   Exit pre-release mode\n", "")
	p.check(p.runtime().PreExit(), 0,
		"Exiting pre-release mode\n\nCurrent pre-release versions:\n  api: 1.1.0-beta.1 → 1.1.0\n\nRun `contractual version` after exiting to finalize versions.\n\n"+
			"✓ Exited pre-release mode\n\nRemoved:\n  - .contractual/pre.json\n\nPre-release tag was: beta\nEntered at: "+date+"\n", "")
	p.absent(".contractual/pre.json")
	if p.versions()["api"].Version != "1.1.0-beta.1" {
		t.Fatal("pre exit changed versions")
	}

	p.write(".contractual/changesets/final.md", "---\napi: patch\n---\n")
	if code := p.runtime().Version(VersionOptions{JSON: true, SyncVersion: true}); code != 0 || p.versions()["api"].Version != "1.1.0" {
		t.Fatalf("finalization failed: exit=%d stderr=%s", code, p.err.String())
	}
}

func TestPreReleaseCorruptionAndMissingDirectory(t *testing.T) {
	p := &versionTestProject{t: t, dir: t.TempDir()}
	for _, run := range []func(Runtime) int{func(r Runtime) int { return r.PreEnter("beta") }, Runtime.PreExit, Runtime.PreStatus} {
		p.check(run(p.runtime()), 1, "", missingContractualDirectory+"\n")
	}
	p = newVersionProject(t)
	p.write(".contractual/pre.json", "{")
	p.check(p.runtime().PreStatus(), 0,
		"Pre-release state file is corrupted.\nRun `contractual pre exit` to reset.\n", "")
	p.check(p.runtime().PreEnter("beta"), 1,
		"Already in pre-release mode: undefined\nRun `contractual pre exit` to leave pre-release mode first.\n", "")
	p.check(p.runtime().PreExit(), 0,
		"Exiting pre-release mode\n\n\n✓ Exited pre-release mode\n\nRemoved:\n  - .contractual/pre.json\n", "")
	p.absent(".contractual/pre.json")
}

func TestPreReleaseTagInterpolation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state string
		tag   string
	}{
		{name: "absent", state: `{"initialVersions":{}}`, tag: "undefined"},
		{name: "null", state: `{"tag":null,"initialVersions":{}}`, tag: "null"},
		{name: "empty", state: `{"tag":"","initialVersions":{}}`, tag: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newVersionProject(t)
			p.write(".contractual/pre.json", tc.state)
			p.check(p.runtime().PreStatus(), 0, "Pre-release Status\n\n  Tag:       "+tc.tag+
				"\n  Since:     Invalid Date\n\nCommands:\n  contractual version    Apply changesets with pre-release versions\n  contractual pre exit   Exit pre-release mode\n", "")
			p.check(p.runtime().PreEnter("beta"), 1,
				"Already in pre-release mode: "+tc.tag+"\nRun `contractual pre exit` to leave pre-release mode first.\n", "")
			p.check(p.runtime().PreExit(), 0,
				"Exiting pre-release mode\n\n\n✓ Exited pre-release mode\n\nRemoved:\n  - .contractual/pre.json\n\nPre-release tag was: "+
					tc.tag+"\nEntered at: Invalid Date\n", "")
		})
	}
	p := newVersionProject(t)
	p.write(".contractual/pre.json", "{}")
	p.check(p.runtime().PreStatus(), 2,
		"Pre-release Status\n\n  Tag:       undefined\n  Since:     Invalid Date\n",
		"Error: Cannot read properties of undefined (reading 'api')\n")
}
