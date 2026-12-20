// SPDX-License-Identifier: Apache-2.0

package governance

import (
	jsonSchemaDiffer "github.com/contractual-dev/contractual/native/packages/differs/jsonschema"
	openAPIDiffer "github.com/contractual-dev/contractual/native/packages/differs/openapi"
	jsonSchemaLinter "github.com/contractual-dev/contractual/native/packages/governance/linters/jsonschema"
	openAPILinter "github.com/contractual-dev/contractual/native/packages/governance/linters/openapi"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// RegisterAllEngines registers the same built-in contract types as the
// TypeScript governance package. Other contract types require custom engines.
func RegisterAllEngines() {
	RegisterLinter(types.ContractTypeOpenAPI, openAPILinter.Lint)
	RegisterLinter(types.ContractTypeJSONSchema, jsonSchemaLinter.LintJsonSchema)
	RegisterDiffer(types.ContractTypeOpenAPI, func(oldPath, newPath string, _ types.DiffOptions) (types.DiffResult, error) {
		return openAPIDiffer.DiffOpenAPI(oldPath, newPath)
	})
	RegisterDiffer(types.ContractTypeJSONSchema, func(oldPath, newPath string, _ types.DiffOptions) (types.DiffResult, error) {
		return jsonSchemaDiffer.DiffJSONSchema(oldPath, newPath)
	})
}

func init() { RegisterAllEngines() }
