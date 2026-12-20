// SPDX-License-Identifier: Apache-2.0

package main

// Only real native package operations are registered here. These bindings are
// built into the test bridge, never the shipping CLI.
func nativeOperations() map[string]operation {
	return map[string]operation{
		"core.walk":                      bind(walk),
		"core.deepEqual":                 bind(deepEqual),
		"core.assembleResult":            bind(assembleResult),
		"openapi.diffObjects":            bind(diffOpenAPIObjects),
		"openapi.diffStructural":         bind(diffOpenAPIStructural),
		"jsonschema.compareSchemas":      bind(compareSchemas),
		"jsonschema.checkCompatibility":  bind(checkCompatibility),
		"jsonschema.lintRules":           bind(lintRules),
		"jsonschema.checkLintRule":       bind(checkLintRule),
		"jsonschema.availableLintRules":  bind(availableLintRules),
		"jsonschema.lintRuleDescription": bind(lintRuleDescription),
		"jsonschema.runLintRules":        bind(runLintRules),
		"jsonschema.lintFile":            bind(lintFile),
		"jsonschema.lintObject":          bind(lintObject),
		"config.resolveContractPaths":    bind(resolveContractPaths),
		"changesets.updateSpecVersion":   bind(updateSpecVersion),
	}
}
