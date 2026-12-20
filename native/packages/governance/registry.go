// SPDX-License-Identifier: Apache-2.0

// Package governance resolves registered native engines and executes custom
// governance commands.
package governance

import (
	"strings"
	"sync"

	"github.com/contractual-dev/contractual/native/packages/types"
)

// engineRegistry preserves the insertion order of the TypeScript Map even
// when an existing engine is replaced. Registration and lookup are safe to use
// concurrently.
type engineRegistry[F any] struct {
	mu      sync.RWMutex
	engines map[types.ContractType]F
	order   []types.ContractType
}

func (r *engineRegistry[F]) register(contractType types.ContractType, engine F) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.engines == nil {
		r.engines = make(map[types.ContractType]F)
	}
	if _, ok := r.engines[contractType]; !ok {
		r.order = append(r.order, contractType)
	}
	r.engines[contractType] = engine
}

func (r *engineRegistry[F]) get(contractType types.ContractType) (F, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	engine, ok := r.engines[contractType]
	return engine, ok
}

func (r *engineRegistry[F]) registeredTypes() []types.ContractType {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append(make([]types.ContractType, 0, len(r.order)), r.order...)
}

var (
	linters engineRegistry[types.LintFn]
	differs engineRegistry[types.DiffFn]
)

// RegisterLinter registers or replaces the linter for a contract type.
func RegisterLinter(contractType types.ContractType, linter types.LintFn) {
	linters.register(contractType, linter)
}

// RegisterDiffer registers or replaces the differ for a contract type.
func RegisterDiffer(contractType types.ContractType, differ types.DiffFn) {
	differs.register(contractType, differ)
}

// GetLinter resolves the override or the registered default for a contract
// type. A disabled override or an unavailable engine returns nil.
func GetLinter(contractType types.ContractType, override types.Optional[types.ToolOverride]) types.LintFn {
	tool := override.Or(types.ToolOverride{})
	if tool.Disabled() {
		return nil
	}

	command, _ := tool.Command()
	if strings.Contains(command, "{spec}") {
		return createCustomLinter(command)
	}
	if engine := resolveBuiltInLinter(command); engine != nil {
		return engine
	}
	engine, _ := linters.get(contractType)
	return engine
}

// GetDiffer resolves the override or the registered default for a contract
// type. A disabled override or an unavailable engine returns nil.
func GetDiffer(contractType types.ContractType, override types.Optional[types.ToolOverride]) types.DiffFn {
	tool := override.Or(types.ToolOverride{})
	if tool.Disabled() {
		return nil
	}

	command, _ := tool.Command()
	if strings.Contains(command, "{old}") || strings.Contains(command, "{new}") {
		return createCustomDiffer(command)
	}
	if engine := resolveBuiltInDiffer(command); engine != nil {
		return engine
	}
	engine, _ := differs.get(contractType)
	return engine
}

func resolveBuiltInLinter(name string) types.LintFn {
	if types.IsContractType(name) {
		if linter, _ := linters.get(types.ContractType(name)); linter != nil {
			return linter
		}
	}
	switch strings.ToLower(name) {
	case "redocly", "openapi-redocly", "spectral":
		linter, _ := linters.get(types.ContractTypeOpenAPI)
		return linter
	case "ajv", "json-schema-ajv":
		linter, _ := linters.get(types.ContractTypeJSONSchema)
		return linter
	default:
		return nil
	}
}

func resolveBuiltInDiffer(name string) types.DiffFn {
	if types.IsContractType(name) {
		if differ, _ := differs.get(types.ContractType(name)); differ != nil {
			return differ
		}
	}
	switch strings.ToLower(name) {
	case "oasdiff", "openapi-oasdiff":
		differ, _ := differs.get(types.ContractTypeOpenAPI)
		return differ
	case "json-schema-differ":
		differ, _ := differs.get(types.ContractTypeJSONSchema)
		return differ
	default:
		return nil
	}
}

func createCustomLinter(template string) types.LintFn {
	return func(specPath string, _ types.LintOptions) (types.LintResult, error) {
		command := replacePlaceholder(template, "{spec}", specPath)
		output, err := ExecuteCustomCommand(command)
		if err != nil {
			return types.LintResult{}, err
		}
		return ParseCustomLintOutput(output), nil
	}
}

func createCustomDiffer(template string) types.DiffFn {
	return func(oldSpecPath, newSpecPath string, _ types.DiffOptions) (types.DiffResult, error) {
		command := replacePlaceholder(template, "{old}", oldSpecPath)
		command = replacePlaceholder(command, "{new}", newSpecPath)
		output, err := ExecuteCustomCommand(command)
		if err != nil {
			return types.DiffResult{}, err
		}
		return ParseCustomDiffOutput(output), nil
	}
}

// Replace only the first occurrence, matching JavaScript String.replace with
// a string replacement. Shell quoting remains under the template's control.
func replacePlaceholder(template, placeholder, replacement string) string {
	before, after, found := strings.Cut(template, placeholder)
	if !found {
		return template
	}
	if strings.Contains(replacement, "$") {
		replacement = strings.NewReplacer(
			"$$", "$",
			"$&", placeholder,
			"$`", before,
			"$'", after,
		).Replace(replacement)
	}
	return before + replacement + after
}

// HasLinter reports whether a linter is registered for a contract type.
func HasLinter(contractType types.ContractType) bool {
	_, ok := linters.get(contractType)
	return ok
}

// HasDiffer reports whether a differ is registered for a contract type.
func HasDiffer(contractType types.ContractType) bool {
	_, ok := differs.get(contractType)
	return ok
}

// GetRegisteredLinterTypes returns the registered types in insertion order.
func GetRegisteredLinterTypes() []types.ContractType {
	return linters.registeredTypes()
}

// GetRegisteredDifferTypes returns the registered types in insertion order.
func GetRegisteredDifferTypes() []types.ContractType {
	return differs.registeredTypes()
}
