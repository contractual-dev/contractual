// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
	"github.com/contractual-dev/contractual/native/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// ResolveOpenAPISpec bundles external references and then resolves local
// references through the shared circular-safe schema resolver.
func ResolveOpenAPISpec(specPath string) (*core.Object, error) {
	bundled, err := bundle.Bundle(specPath)
	if err != nil {
		return nil, err
	}
	resolved := core.ResolveRefs(bundled)
	spec, ok := core.AsObject(resolved.Schema)
	if !ok {
		return nil, fmt.Errorf("expected an OpenAPI document object: %s", specPath)
	}
	return spec, nil
}

// DiffOpenAPI compares two OpenAPI files and returns classified changes.
func DiffOpenAPI(oldSpecPath, newSpecPath string) (types.DiffResult, error) {
	oldSpec, err := ResolveOpenAPISpec(oldSpecPath)
	if err != nil {
		return types.DiffResult{}, err
	}
	newSpec, err := ResolveOpenAPISpec(newSpecPath)
	if err != nil {
		return types.DiffResult{}, err
	}
	return DiffOpenAPIObjects(oldSpec, newSpec), nil
}
