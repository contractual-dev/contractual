// SPDX-License-Identifier: Apache-2.0

package workspace

import "slices"

// Dependents lists explicit declarations for a single reference. A missing
// consumer means no local service declared it. Runtime use remains unknown.
type Dependents struct {
	Providers []string `json:"providers,omitempty"`
	Consumers []string `json:"consumers,omitempty"`
}

// DeclaredDependencies indexes an inspected project's services by exact
// reference. Local names and scoped npm packages are distinct identities.
// Never infer a dependency by suffix or connect references transitively.
func DeclaredDependencies(services []Service) map[string]Dependents {
	index := make(map[string]Dependents)
	for _, service := range services {
		for _, ref := range service.Provides {
			d := index[ref]
			d.Providers = append(d.Providers, service.Name)
			index[ref] = d
		}
		for _, ref := range service.Consumes {
			d := index[ref]
			d.Consumers = append(d.Consumers, service.Name)
			index[ref] = d
		}
	}
	for _, d := range index {
		slices.Sort(d.Providers)
		slices.Sort(d.Consumers)
	}
	return index
}
