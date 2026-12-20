// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"

	"github.com/contractual-dev/contractual/native/packages/governance/linters/jsonschema"
	"github.com/contractual-dev/contractual/native/packages/types"
)

type ruleMetadata struct {
	ID          string             `json:"id"`
	Description string             `json:"description"`
	Severity    types.LintSeverity `json:"severity"`
}

func lintRules(_ struct{}) (result, error) {
	metadata := make([]ruleMetadata, 0, len(jsonschema.LintRules))
	for _, rule := range jsonschema.LintRules {
		metadata = append(metadata, ruleMetadata{rule.ID, rule.Description, rule.Severity})
	}
	return value(metadata), nil
}

func availableLintRules(_ struct{}) (result, error) {
	return value(types.Array[string](jsonschema.GetAvailableRules())), nil
}

type lintRuleParams struct {
	ID string `json:"id"`
}

func lintRuleDescription(params lintRuleParams) (result, error) {
	description, ok := jsonschema.GetRuleDescription(params.ID)
	if !ok {
		return value(nil), nil
	}
	return value(description), nil
}

type checkRuleParams struct {
	ID       string          `json:"id"`
	Schema   json.RawMessage `json:"schema"`
	Path     string          `json:"path"`
	Root     json.RawMessage `json:"root"`
	SameRoot bool            `json:"sameRoot"`
}

func checkLintRule(params checkRuleParams) (result, error) {
	schema, err := object(params.Schema)
	if err != nil {
		return result{}, err
	}
	root := schema
	if !params.SameRoot {
		root, err = object(params.Root)
		if err != nil {
			return result{}, err
		}
	}
	for _, rule := range jsonschema.LintRules {
		if rule.ID == params.ID {
			return value(types.Array[types.LintIssue](rule.Check(schema, params.Path, root))), nil
		}
	}
	return result{}, fmt.Errorf("unknown lint rule %q", params.ID)
}

type runLintParams struct {
	Schema        json.RawMessage `json:"schema"`
	EnabledRules  []string        `json:"enabledRules"`
	DisabledRules []string        `json:"disabledRules"`
}

func ruleSet(ids []string) map[string]struct{} {
	if ids == nil {
		return nil
	}
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

func runLintRules(params runLintParams) (result, error) {
	schema, err := schema(params.Schema)
	if err != nil {
		return result{}, err
	}
	issues := jsonschema.RunLintRules(schema, ruleSet(params.EnabledRules), ruleSet(params.DisabledRules))
	return value(types.Array[types.LintIssue](issues)), nil
}

type lintFileParams struct {
	SpecPath string            `json:"specPath"`
	Options  types.LintOptions `json:"options"`
}

func lintFile(params lintFileParams) (result, error) {
	linted, err := jsonschema.LintJsonSchema(params.SpecPath, params.Options)
	return returned(linted, nil, "Error", err), nil
}

type lintObjectParams struct {
	Schema  json.RawMessage   `json:"schema"`
	Options types.LintOptions `json:"options"`
}

func lintObject(params lintObjectParams) (result, error) {
	schema, err := schema(params.Schema)
	if err != nil {
		return result{}, err
	}
	linted, err := jsonschema.LintJsonSchemaObject(schema, params.Options)
	return returned(linted, nil, "Error", err), nil
}
