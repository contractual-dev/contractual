// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/contractual-dev/contractual/packages/cli/utils"
)

type Service struct {
	Name     string   `json:"name"`
	Provides []string `json:"provides,omitempty"`
	Consumes []string `json:"consumes,omitempty"`
}

// IsLegacyConfig distinguishes the old registration list from optional
// per-contract settings in a directory-based workspace.
func IsLegacyConfig(data []byte) bool {
	document, _ := utils.ParseYAML(data)
	settings, _ := document.(map[string]any)
	_, legacy := settings["contracts"].([]any)
	return legacy
}

func parseConfig(data []byte) (map[string]any, error) {
	document, err := utils.ParseYAML(data)
	if err != nil {
		return nil, err
	}
	config, ok := document.(map[string]any)
	if !ok {
		return nil, errors.New("expected a project configuration object")
	}
	for key := range config {
		for _, field := range []string{"services", "contracts"} {
			if key != field && strings.EqualFold(key, field) {
				return nil, fmt.Errorf("invalid field %q, use %q", key, field)
			}
		}
	}
	if _, legacy := config["contracts"].([]any); legacy {
		return nil, errors.New("legacy contracts list detected, preserve your originals, remove the old contracts list and run contractual project init")
	}
	return config, nil
}

func parseServices(config map[string]any) ([]Service, error) {
	raw, exists := config["services"]
	if !exists {
		return []Service{}, nil
	}
	rows, ok := raw.([]any)
	if !ok {
		return nil, errors.New("services must be a list")
	}
	services := make([]Service, len(rows))
	for i, row := range rows {
		fields, ok := row.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("services[%d] must be an object", i)
		}
		service := &services[i]
		service.Name, _ = fields["name"].(string)
		for field, value := range fields {
			switch field {
			case "name":
				continue
			case "provides", "consumes":
				refs, ok := value.([]any)
				if !ok {
					return nil, fmt.Errorf("services[%d].%s must be a list", i, field)
				}
				for _, ref := range refs {
					name, ok := ref.(string)
					if !ok || strings.TrimSpace(name) == "" {
						return nil, fmt.Errorf("services[%d].%s requires nonempty names", i, field)
					}
					if field == "consumes" {
						service.Consumes = append(service.Consumes, name)
					} else {
						service.Provides = append(service.Provides, name)
					}
				}
			default:
				return nil, fmt.Errorf("unknown field services[%d].%s", i, field)
			}
		}
	}
	return services, nil
}

var scopedPackage = regexp.MustCompile(`^@[a-z0-9~-][a-z0-9._~-]*/[a-z0-9~-][a-z0-9._~-]*$`)

// ValidPackageName reports whether a package can be registered for publication.
func ValidPackageName(name string) bool {
	return len(name) <= 214 && scopedPackage.MatchString(name)
}

func validateServices(services []Service, contracts []Contract) error {
	local := make(map[string]bool, len(contracts))
	for _, c := range contracts {
		local[c.Name] = true
	}
	names := make(map[string]bool, len(services))
	for i, service := range services {
		if strings.TrimSpace(service.Name) == "" {
			return fmt.Errorf("services[%d] is missing a name", i)
		}
		if names[service.Name] {
			return fmt.Errorf("duplicate service name %q", service.Name)
		}
		names[service.Name] = true
		if err := service.validateRefs("provides", service.Provides, local); err != nil {
			return err
		}
		if err := service.validateRefs("consumes", service.Consumes, local); err != nil {
			return err
		}
	}
	return nil
}

func (s Service) validateRefs(field string, refs []string, local map[string]bool) error {
	seen := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if seen[ref] {
			return fmt.Errorf("service %q: duplicate %s reference %q", s.Name, field, ref)
		}
		seen[ref] = true
		if field == "consumes" && strings.HasPrefix(ref, "@") {
			if !ValidPackageName(ref) {
				return fmt.Errorf("service %q consumes invalid scoped npm package %q", s.Name, ref)
			}
		} else if !local[ref] {
			return fmt.Errorf("service %q %s unresolved local contract %q", s.Name, field, ref)
		}
	}
	return nil
}
