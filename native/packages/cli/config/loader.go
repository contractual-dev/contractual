// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/contractual-dev/contractual/native/packages/cli/utils"
	"github.com/contractual-dev/contractual/native/packages/types"
)

const (
	maxGlobPatternLength = 1024
	maxGlobNesting       = 32
)

// ConfigError indicates that configuration could not be parsed or validated.
type ConfigError struct {
	Message string
}

func (e *ConfigError) Error() string { return e.Message }

func validateGlobPattern(pattern, contractName string) error {
	if len(utf16.Encode([]rune(pattern))) > maxGlobPatternLength {
		return &ConfigError{fmt.Sprintf("Glob for contract \"%s\" exceeds %d characters after resolving its path", contractName, maxGlobPatternLength)}
	}
	var nesting []byte
	var quote byte
	brackets := 0
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		if ch == '\\' {
			i++
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if brackets > 0 {
			if ch == '[' {
				brackets++
			} else if ch == ']' {
				brackets--
			}
			continue
		}
		switch ch {
		case '[':
			brackets++
		case '"', '\'', '`':
			quote = ch
		case '{', '(':
			nesting = append(nesting, ch)
			if len(nesting) > maxGlobNesting {
				return &ConfigError{fmt.Sprintf("Glob for contract \"%s\" exceeds %d levels of brace/parenthesis nesting", contractName, maxGlobNesting)}
			}
		case '}', ')':
			if len(nesting) > 0 {
				last := nesting[len(nesting)-1]
				if (last == '{' && ch == '}') || (last == '(' && ch == ')') {
					nesting = nesting[:len(nesting)-1]
				}
			}
		}
	}
	return nil
}

// FindConfigFile searches the requested directory and its immediate parent. An empty
// result means that neither contractual.yaml nor contractual.yml was found.
func FindConfigFile(startDir ...string) string {
	return utils.FindAncestorEntry([]string{"contractual.yaml", "contractual.yml"}, startDir...)
}

// ParseConfigFile reads and parses YAML. I/O errors are returned as-is.
func ParseConfigFile(configPath string) (any, error) {
	content, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	value, err := utils.ParseYAML(content)
	if err != nil {
		return nil, &ConfigError{fmt.Sprintf("Failed to parse %s: %s", configPath, err)}
	}
	return value, nil
}

// ResolveContractPaths preserves configuration order, taking the first file
// matching a glob. Missing direct paths are retained; unmatched globs are
// omitted. Warnings are written to stderr unless a writer is supplied.
func ResolveContractPaths(config types.ContractualConfig, configDir string, warnings ...io.Writer) (types.Array[types.ResolvedContract], error) {
	var warning io.Writer = os.Stderr
	if len(warnings) > 0 && warnings[0] != nil {
		warning = warnings[0]
	}
	resolved := types.Array[types.ResolvedContract]{}
	for _, contract := range config.Contracts {
		pattern := contract.Path
		absolute := pattern
		if !filepath.IsAbs(absolute) {
			absolute = filepath.Join(configDir, absolute)
		}
		absolute, err := filepath.Abs(absolute)
		if err != nil {
			return nil, err
		}
		if strings.Contains(pattern, "*") {
			if err := validateGlobPattern(absolute, contract.Name); err != nil {
				return nil, err
			}
			matches, err := utils.GlobFiles([]string{absolute}, configDir, nil)
			if err != nil {
				return nil, &ConfigError{fmt.Sprintf("Glob for contract %q: %s", contract.Name, err)}
			}
			if len(matches) == 0 {
				fmt.Fprintf(warning, "Warning: No files matched pattern \"%s\" for contract \"%s\"\n", pattern, contract.Name)
				continue
			}
			absolute = matches[0]
		} else if _, err := os.Stat(absolute); err != nil {
			fmt.Fprintf(warning, "Warning: File not found \"%s\" for contract \"%s\"\n", pattern, contract.Name)
		}
		resolved = append(resolved, types.ResolvedContract{ContractDefinition: contract, AbsolutePath: absolute})
	}
	return resolved, nil
}

// LoadConfigFromPath parses, validates and resolves a configuration.
func LoadConfigFromPath(configPath string, warnings ...io.Writer) (types.ResolvedConfig, error) {
	var result types.ResolvedConfig
	parsed, err := ParseConfigFile(configPath)
	if err != nil {
		return result, err
	}
	validation := ValidateConfig(parsed)
	if !validation.Valid {
		return result, &ConfigError{fmt.Sprintf("Invalid configuration in %s:\n%s", configPath, FormatValidationErrors(validation.Errors))}
	}
	wire, err := json.Marshal(parsed)
	if err != nil {
		return result, err
	}
	var cfg types.ContractualConfig
	if err := json.Unmarshal(wire, &cfg); err != nil {
		return result, err
	}
	dir := filepath.Dir(configPath)
	contracts, err := ResolveContractPaths(cfg, dir, warnings...)
	if err != nil {
		return result, err
	}
	return types.ResolvedConfig{
		Contracts: contracts, Versioning: cfg.Versioning, Changeset: cfg.Changeset,
		AI: cfg.AI, ConfigDir: dir, ConfigPath: configPath,
	}, nil
}

// LoadConfig discovers a configuration file from the supplied directory, or
// from the process working directory if no directory is specified.
func LoadConfig(startDir ...string) (types.ResolvedConfig, error) {
	dir := "."
	if len(startDir) > 0 {
		dir = startDir[0]
	}
	return LoadConfigWithWarnings(dir, os.Stderr)
}

// LoadConfigWithWarnings is LoadConfig with an explicit warning destination.
func LoadConfigWithWarnings(startDir string, warnings io.Writer) (types.ResolvedConfig, error) {
	path := FindConfigFile(startDir)
	if path == "" {
		return types.ResolvedConfig{}, &ConfigError{"No contractual.yaml found. Run `contractual init` to get started."}
	}
	return LoadConfigFromPath(path, warnings)
}
