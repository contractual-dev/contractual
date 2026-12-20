// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// Lint implements the shared Contractual linter entry point. Configuration is
// discovered from the working directory, matching the legacy integration.
func Lint(specPath string, _ types.LintOptions) (types.LintResult, error) {
	result := types.LintResult{SpecPath: specPath, Errors: types.Array[types.LintIssue]{}, Warnings: types.Array[types.LintIssue]{}}
	conf, err := loadConfig()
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
	result.Errors = append(result.Errors, types.LintIssue{
		Path: "/", Rule: types.Some("parse-error"), Severity: types.LintSeverityError, Message: err.Error(),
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
	return lintDocument(document.Root, location{document.Source, "#/"}, draft, rules, documentResolver(document), conf.resolverOptions.DoNotResolveExamples)
}

func documentResolver(document *bundle.Document) referenceResolver {
	return func(from location, ref string) (resolvedReference, error) {
		target, err := document.Resolve(ref, from.source)
		if err == nil {
			resolved := resolvedReference{value: target.Value, at: location{target.Source, target.Pointer}}
			for _, hop := range target.Chain {
				resolved.chain = append(resolved.chain, resolvedReference{value: hop.Value, at: location{hop.Source, hop.Pointer}})
			}
			return resolved, nil
		}
		return resolvedReference{}, err
	}
}
