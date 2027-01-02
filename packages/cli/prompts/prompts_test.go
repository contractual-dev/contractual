// SPDX-License-Identifier: Apache-2.0

package prompts

import (
	"bytes"
	"strings"
	"testing"
)

func TestNonInteractiveDefaults(t *testing.T) {
	for _, variable := range []string{"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "CIRCLECI"} {
		t.Setenv(variable, "")
	}
	var output bytes.Buffer
	p := Prompter{Input: strings.NewReader("unused"), Output: &output}
	if p.ShouldPrompt(Options{}) {
		t.Fatal("prompts require both input and output terminals")
	}
	if value, err := p.Confirm("Proceed?", false, Options{Yes: true, Interactive: true}); err != nil || value {
		t.Fatalf("yes flag must use the specified default, got %v, %v", value, err)
	}
	if value, err := p.Select("Version", VersionChoices, "1.0.0", Options{}); err != nil || value != "1.0.0" {
		t.Fatalf("default selection: %q, %v", value, err)
	}
	if output.Len() != 0 {
		t.Fatalf("unexpected prompt output: %q", output.String())
	}

	t.Setenv("GITHUB_ACTIONS", "true")
	if !IsCI() || !p.ShouldPrompt(Options{Interactive: true}) {
		t.Fatal("interactive override must also work in CI")
	}
}

func TestForcedInteractivePromptsUseConsecutiveAnswers(t *testing.T) {
	var output bytes.Buffer
	p := Prompter{Input: strings.NewReader("Custom\ninvalid\n1.2.3-beta.1\nno\n\n"), Output: &output}
	options := Options{Interactive: true}
	if selection, err := p.Select("Version", VersionChoices, "0.0.0", options); err != nil || selection != "custom" {
		t.Fatalf("selection: %q, %v", selection, err)
	}
	if version, err := p.Version("Enter version:", "0.0.0", options); err != nil || version != "1.2.3-beta.1" {
		t.Fatalf("version: %q, %v", version, err)
	}
	if !strings.Contains(output.String(), "Please enter a valid semver version") {
		t.Fatalf("missing invalid-version validation: %s", output.String())
	}
	if proceed, err := p.Confirm("Proceed?", true, options); err != nil || proceed {
		t.Fatalf("confirmation: %v, %v", proceed, err)
	}
	if name, err := p.InputText("Name:", "name", options); err != nil || name != "name" {
		t.Fatalf("default input: %q, %v", name, err)
	}
}
