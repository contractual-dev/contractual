// SPDX-License-Identifier: Apache-2.0

package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// ContractType is a supported schema format.
type ContractType string

const (
	ContractTypeOpenAPI    ContractType = "openapi"
	ContractTypeJSONSchema ContractType = "json-schema"
	ContractTypeAsyncAPI   ContractType = "asyncapi"
	ContractTypeODCS       ContractType = "odcs"
)

// ContractTypes lists all supported contract types in configuration order.
// Treat this enumeration as read-only.
var ContractTypes = [...]ContractType{
	ContractTypeOpenAPI,
	ContractTypeJSONSchema,
	ContractTypeAsyncAPI,
	ContractTypeODCS,
}

// IsContractType checks whether a string or ContractType is supported.
func IsContractType(value any) bool {
	contractType, ok := enumValue[ContractType](value)
	return ok && slices.Contains(ContractTypes[:], contractType)
}

// ToolOverride is a tool name or command string, or false to disable a tool.
// An omitted override is represented by the enclosing Optional[ToolOverride].
type ToolOverride struct {
	command  string
	disabled bool
}

// StringOverride selects a named tool or a custom command.
func StringOverride(command string) ToolOverride {
	return ToolOverride{command: command}
}

// DisabledOverride disables the linter or differ.
func DisabledOverride() ToolOverride {
	return ToolOverride{disabled: true}
}

// Command returns the override string and true when the override is a string.
func (o ToolOverride) Command() (string, bool) { return o.command, !o.disabled }

// Disabled reports whether the override was explicitly false.
func (o ToolOverride) Disabled() bool { return o.disabled }

func (o ToolOverride) MarshalJSON() ([]byte, error) {
	if o.disabled {
		return []byte("false"), nil
	}
	return encodeJSON(o.command)
}

func (o *ToolOverride) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("false")) {
		*o = DisabledOverride()
		return nil
	}
	if len(data) == 0 || data[0] != '"' {
		return fmt.Errorf("tool override must be a string or false")
	}
	var command string
	if err := json.Unmarshal(data, &command); err != nil {
		return err
	}
	*o = StringOverride(command)
	return nil
}

// ContractDefinition describes a single contract as declared in configuration.
type ContractDefinition struct {
	Name        string                  `json:"name"`
	Type        ContractType            `json:"type"`
	Path        string                  `json:"path"`
	Lint        Optional[ToolOverride]  `json:"lint,omitzero"`
	Breaking    Optional[ToolOverride]  `json:"breaking,omitzero"`
	SyncVersion Optional[bool]          `json:"syncVersion,omitzero"`
	Generate    Optional[Array[string]] `json:"generate,omitzero"`
}

// ChangesetConfig controls automatic classification and PR requirements.
type ChangesetConfig struct {
	AutoDetect  Optional[bool] `json:"autoDetect,omitzero"`
	RequireOnPR Optional[bool] `json:"requireOnPR,omitzero"`
}

// AIProvider identifies a supported LLM provider.
type AIProvider string

const AIProviderAnthropic AIProvider = "anthropic"

// AIFeatures controls individual AI integrations.
type AIFeatures struct {
	Explain   Optional[bool] `json:"explain,omitzero"`
	Changelog Optional[bool] `json:"changelog,omitzero"`
	Enhance   Optional[bool] `json:"enhance,omitzero"`
}

// AIConfig defines the AI provider, model and features.
type AIConfig struct {
	Provider Optional[AIProvider] `json:"provider,omitzero"`
	Model    Optional[string]     `json:"model,omitzero"`
	Features Optional[AIFeatures] `json:"features,omitzero"`
}

// VersioningMode determines whether contracts have individual or shared versions.
type VersioningMode string

const (
	VersioningModeIndependent VersioningMode = "independent"
	VersioningModeFixed       VersioningMode = "fixed"
)

// VersioningConfig is the versioning section of the configuration file.
type VersioningConfig struct {
	Mode VersioningMode `json:"mode,omitempty"`
}

// ContractualConfig describes the contents of contractual.yaml.
type ContractualConfig struct {
	Contracts  Array[ContractDefinition]  `json:"contracts"`
	Versioning Optional[VersioningConfig] `json:"versioning,omitzero"`
	Changeset  Optional[ChangesetConfig]  `json:"changeset,omitzero"`
	AI         Optional[AIConfig]         `json:"ai,omitzero"`
}

// ResolvedContract contains a contract definition and its absolute spec path.
type ResolvedContract struct {
	ContractDefinition
	AbsolutePath string `json:"absolutePath"`
}

// ResolvedConfig contains resolved contracts and configuration paths.
type ResolvedConfig struct {
	Contracts  Array[ResolvedContract]    `json:"contracts"`
	Versioning Optional[VersioningConfig] `json:"versioning,omitzero"`
	Changeset  Optional[ChangesetConfig]  `json:"changeset,omitzero"`
	AI         Optional[AIConfig]         `json:"ai,omitzero"`
	ConfigDir  string                     `json:"configDir"`
	ConfigPath string                     `json:"configPath"`
}
