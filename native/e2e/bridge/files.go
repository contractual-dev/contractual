// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/changesets"
	"github.com/contractual-dev/contractual/native/packages/cli/config"
	"github.com/contractual-dev/contractual/native/packages/types"
)

type configParams struct {
	Config    types.ContractualConfig `json:"config"`
	ConfigDir string                  `json:"configDir"`
}

type warningWriter struct {
	messages []string
}

// The config package emits each warning with one newline-terminated writer call.
// Preserve each warning separately for the existing console.warn spies.
func (writer *warningWriter) Write(data []byte) (int, error) {
	writer.messages = append(writer.messages, strings.TrimSuffix(string(data), "\n"))
	return len(data), nil
}

func resolveContractPaths(params configParams) (result, error) {
	var warnings warningWriter
	contracts, err := config.ResolveContractPaths(params.Config, params.ConfigDir, &warnings)
	kind := "Error"
	var configErr *config.ConfigError
	if errors.As(err, &configErr) {
		kind = "ConfigError"
	}
	return returned(contracts, warnings.messages, kind, err), nil
}

type updateSpecParams struct {
	SpecPath     string             `json:"specPath"`
	NewVersion   string             `json:"newVersion"`
	ContractType types.ContractType `json:"contractType"`
}

func updateSpecVersion(params updateSpecParams) (result, error) {
	var warnings []string
	updated, err := changesets.UpdateSpecVersion(params.SpecPath, params.NewVersion, params.ContractType, func(message string) {
		warnings = append(warnings, message)
	})
	return returned(updated, warnings, "Error", err), nil
}
