// SPDX-License-Identifier: Apache-2.0

package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Project applies identical offline file selection, mapping and metadata
// projection for a proposal, a local preview and the approved publisher.
func Project(source Source, contract, version string) (Payload, error) {
	source.Manifest = source.Files["package.json"]
	selected := Select(source)
	if selected.Problem != "" {
		chain := strings.Join(selected.Chain, " -> ")
		if len(selected.Chain) > 0 {
			if _, exists := source.Files[selected.Chain[len(selected.Chain)-1]]; exists && selected.Problem == "unavailable-reference" {
				return Payload{}, fmt.Errorf("npm files selection omits required path %s", chain)
			}
			return Payload{}, fmt.Errorf("invalid %s distribution: %s: missing or unresolved path %s", contract, selected.Problem, chain)
		}
		return Payload{}, fmt.Errorf("invalid %s distribution: %s", contract, selected.Problem)
	}
	meta := make(map[string]any)
	if source.Manifest != "" {
		var err error
		meta, err = DecodeMetadata(source.Manifest)
		if err != nil {
			return Payload{}, errors.New("invalid producer manifest")
		}
		for key := range meta {
			switch key {
			case "name", "version", "description", "license", "homepage", "repository", "keywords", "author", "bugs":
			default:
				delete(meta, key)
			}
		}
	}
	metadata, err := json.Marshal(meta)
	if err != nil {
		return Payload{}, err
	}
	payload := Payload{
		Name: contract, Version: version, Type: source.Type, Entrypoint: source.Entrypoint,
		Metadata: string(metadata), Files: make(map[string]File),
	}
	for name, data := range selected.Files {
		role := "reference"
		switch {
		case name == source.Entrypoint:
			role = "entrypoint"
		case name == "LICENSE" || name == "LICENSE.md" || name == "LICENSE.txt":
			role = "license"
		case strings.HasSuffix(strings.ToLower(name), ".md"):
			role = "documentation"
		}
		payload.Files[name] = File{Role: role, Data: data}
	}
	return payload, nil
}
