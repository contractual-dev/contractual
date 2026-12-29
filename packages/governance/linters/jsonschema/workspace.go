// SPDX-License-Identifier: Apache-2.0

package jsonschema

import (
	"errors"
	"os"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
	engine "github.com/santhosh-tekuri/jsonschema/v6"
)

// LintWorkspace validates the declared dialect using only embedded meta-schemas.
// The document is always instance data, never a schema URL to load. Reference
// selection and containment are checked by the workspace reader before lint.
func LintWorkspace(filename string) (types.LintResult, error) {
	raw, err := os.ReadFile(filename)
	if err != nil {
		return types.LintResult{}, err
	}
	schema, err := core.ParseJSON(raw)
	if err != nil {
		return types.LintResult{}, err
	}
	var dialect string
	if obj, ok := core.AsObject(schema); ok {
		dialect, _ = obj.Get("$schema").(string)
	}
	if dialect == "" {
		result, err := lintJsonSchemaObject(schema, nil, true)
		result.SpecPath = filename
		return result, err
	}
	// Allow HTTP and HTTPS spellings but compile only the library's constants.
	scheme, normalized, _ := strings.Cut(strings.TrimSuffix(dialect, "#"), "://")
	if scheme != "http" && scheme != "https" {
		return types.LintResult{}, errors.New("unsupported JSON Schema dialect")
	}
	for _, draft := range []*engine.Draft{engine.Draft4, engine.Draft6, engine.Draft7, engine.Draft2019, engine.Draft2020} {
		_, canonical, _ := strings.Cut(draft.String(), "://")
		if normalized != canonical {
			continue
		}
		validator, err := engine.NewCompiler().Compile(draft.String())
		if err != nil {
			return types.LintResult{}, err
		}
		result, err := lintJsonSchemaObject(schema, types.LintOptions{"skipMetaValidation": true}, true)
		result.SpecPath = filename
		if err != nil {
			return result, err
		}
		if problem := validator.Validate(engineValue(schema)); problem != nil {
			// The validator groups failures under references. Descend through
			// wrappers but retain the common owner for multiple diagnostics.
			pointer := ""
			var invalid *engine.ValidationError
			if errors.As(problem, &invalid) {
				for len(invalid.Causes) == 1 {
					invalid = invalid.Causes[0]
				}
				pointer = core.JoinPath("", invalid.InstanceLocation...)
			}
			result.Errors = append(result.Errors, issue(pointer, "invalid-schema", failure, problem.Error()))
		}
		return result, nil
	}
	return types.LintResult{}, errors.New("unsupported JSON Schema dialect, specify a supported $schema URI")
}
