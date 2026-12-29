// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/contractual-dev/contractual/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/packages/types"
)

// Lint implements the shared Contractual linter entry point. Configuration is
// discovered from the working directory, matching the legacy integration.
func Lint(specPath string, _ types.LintOptions) (types.LintResult, error) {
	conf, err := loadConfig()
	return lintConfigured(specPath, conf, err)
}

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("contract lint requires local references")
}

// LintWorkspace validates the specification and local reference graph by
// default. Style policy is opt-in through an authored redocly.yaml. Keep the
// existing legacy preset and config discovery behavior separate.
func LintWorkspace(dir, specPath string) (types.LintResult, error) {
	layers := []bundle.ConfigLayer{{Preset: "spec"}}
	filename := filepath.Join(dir, "redocly.yaml")
	client := &http.Client{Transport: offlineTransport{}}
	if info, err := os.Lstat(filename); err == nil {
		if !info.Mode().IsRegular() {
			return types.LintResult{}, fmt.Errorf("expected a regular redocly.yaml")
		}
		layers, err = bundle.ConfigLayersWithOptions(filename, bundle.Options{HTTPClient: client})
		if err != nil {
			return types.LintResult{}, err
		}
	} else if !os.IsNotExist(err) {
		return types.LintResult{}, err
	}
	conf, err := mergeConfigRules(layers)
	if err != nil {
		return types.LintResult{}, err
	}
	conf.layers = layers
	conf.workspaceDir = dir
	conf.resolverOptions = bundle.ConfigResolverOptions(layers)
	conf.resolverOptions.HTTPClient = client
	conf.resolverOptions.PreserveEmptyKeys = true
	return lintConfigured(specPath, conf, nil)
}

func lintConfigured(specPath string, conf *config, err error) (types.LintResult, error) {
	result := types.LintResult{SpecPath: specPath, Errors: types.Array[types.LintIssue]{}, Warnings: types.Array[types.LintIssue]{}}
	if err == nil {
		var issues []types.LintIssue
		issues, err = lintFile(specPath, conf)
		if err == nil {
			for _, issue := range issues {
				if issue.Severity == types.LintSeverityError {
					result.Errors = append(result.Errors, issue)
				} else {
					result.Warnings = append(result.Warnings, issue)
				}
			}
			return result, nil
		}
	}
	root := "/"
	if conf != nil && conf.workspaceDir != "" {
		root = ""
	}
	result.Errors = append(result.Errors, types.LintIssue{
		Path: root, Rule: types.Some("parse-error"), Severity: types.LintSeverityError, Message: err.Error(),
	})
	return result, nil
}

func lintFile(path string, conf *config) ([]types.LintIssue, error) {
	document, err := bundle.OpenWithOptions(path, conf.resolverOptions)
	if err != nil {
		return nil, err
	}
	version := document.Root.Get("openapi")
	if version == nil || valueType(version) == "undefined" {
		return nil, fmt.Errorf("Unsupported specification")
	}
	if _, ok := version.(string); !ok {
		got := valueType(version)
		if got == "integer" {
			got = "number"
		}
		return nil, fmt.Errorf("Invalid OpenAPI version: should be a string but got %q", got)
	}
	draft := ""
	for _, supported := range []string{"3.0", "3.1"} {
		if strings.HasPrefix(str(version), supported+".") {
			draft = supported
			break
		}
	}
	if draft == "" {
		return nil, fmt.Errorf("native OpenAPI lint does not support OpenAPI version %q", str(version))
	}
	if err := bundle.ValidateConfigLayers(conf.layers, str(version)); err != nil {
		return nil, executableConfigError(err)
	}
	rules := conf.forDraft(draft)
	if err := validateSettings(draft, rules); err != nil {
		return nil, err
	}
	return lintDocument(document, draft, rules, conf.resolverOptions.DoNotResolveExamples, conf.workspaceDir)
}

func documentResolver(document *bundle.Document, legacy bool) referenceResolver {
	at := func(target bundle.Target) location {
		if legacy && target.Pointer == "#/" {
			target.Pointer = "#"
		}
		return location{target.Source, target.Pointer}
	}
	return func(from location, ref string) (resolvedReference, error) {
		target, err := document.Resolve(ref, from.source)
		if err == nil {
			resolved := resolvedReference{value: target.Value, at: at(target)}
			for _, hop := range target.Chain {
				resolved.chain = append(resolved.chain, resolvedReference{value: hop.Value, at: at(hop)})
			}
			return resolved, nil
		}
		return resolvedReference{}, err
	}
}
