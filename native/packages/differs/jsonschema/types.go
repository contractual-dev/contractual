// SPDX-License-Identifier: Apache-2.0

// Package jsonschema detects and classifies structural changes between JSON
// Schema versions. It also exposes a Strands-compatible comparison API.
package jsonschema

import (
	"encoding/json"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// StrandsCompatibility is the compatibility status of a trace or comparison.
type StrandsCompatibility string

const (
	StrandsIncompatible StrandsCompatibility = "incompatible"
	StrandsCompatible   StrandsCompatibility = "compatible"
	StrandsUnknown      StrandsCompatibility = "unknown"
)

// StrandsVersion is the version bump implied by a comparison. A nil pointer
// to StrandsVersion represents an indeterminate bump (JSON null).
type StrandsVersion string

const (
	StrandsEqual StrandsVersion = "equal"
	StrandsPatch StrandsVersion = "patch"
	StrandsMinor StrandsVersion = "minor"
	StrandsMajor StrandsVersion = "major"
)

// StrandsTrace identifies a change using JSON Pointers in the source (left)
// and target (right). A missing side is represented by nil (JSON null).
type StrandsTrace struct {
	Compatibility StrandsCompatibility `json:"compatibility"`
	Left          *string              `json:"left"`
	Right         *string              `json:"right"`
}

// SemanticVersion contains the numeric components and normalized text of a
// version. The components use JS Number precision, as in the Strands API.
type SemanticVersion struct {
	Major   float64 `json:"major"`
	Minor   float64 `json:"minor"`
	Patch   float64 `json:"patch"`
	Version string  `json:"version"`
}

// MarshalJSON follows JSON.stringify's treatment of non-finite JS numbers.
func (v SemanticVersion) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Major   core.Number `json:"major"`
		Minor   core.Number `json:"minor"`
		Patch   core.Number `json:"patch"`
		Version string      `json:"version"`
	}{
		Major:   core.Number(v.Major),
		Minor:   core.Number(v.Minor),
		Patch:   core.Number(v.Patch),
		Version: v.Version,
	})
}

// CompareResult is the Strands-compatible comparison response.
type CompareResult struct {
	Version    *StrandsVersion           `json:"version"`
	Traces     types.Array[StrandsTrace] `json:"traces"`
	NewVersion *SemanticVersion          `json:"newVersion"`
	Message    types.Optional[string]    `json:"message,omitzero"`
}

// CompareOptions provides an optional current version and draft. The draft
// field is accepted for API compatibility; comparison uses the same walker
// for all supported drafts.
type CompareOptions struct {
	CurrentVersion string          `json:"currentVersion,omitempty"`
	Draft          JsonSchemaDraft `json:"draft,omitempty"`
}

// JsonSchemaDraft is a supported draft identifier in the Strands API.
type JsonSchemaDraft string

const (
	Draft07     JsonSchemaDraft = "draft-07"
	Draft201909 JsonSchemaDraft = "draft-2019-09"
	Draft202012 JsonSchemaDraft = "draft-2020-12"
)
