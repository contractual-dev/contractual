// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"fmt"
	"os"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/contractual-dev/contractual/native/packages/differs/core"
)

// Redocly derives the default config from a single CWD redocly.yaml file. Lint
// settings do not change bundle behavior, while resolver settings are shared.
func loadResolverOptions() (Options, error) {
	config, err := loadConfig()
	if err != nil {
		return Options{}, err
	}
	return resolverOptions(config), nil
}

func loadConfig() (*core.Object, error) {
	if _, err := os.Stat("redocly.yaml"); os.IsNotExist(err) {
		return core.NewObject(), nil
	} else if err != nil {
		return nil, err
	}
	source, err := canonicalSource("", "redocly.yaml")
	if err != nil {
		return nil, err
	}
	return loadConfigAt(source, map[string]bool{})
}
func loadConfigAt(source string, active map[string]bool) (*core.Object, error) {
	if active[source] {
		return nil, fmt.Errorf("circular Redocly config extends: %s", source)
	}
	active[source] = true
	defer delete(active, source)
	loader := &documentLoader{docs: map[string]loadedDocument{}, failures: map[string]error{}}
	document, err := loader.load(source, true)
	if err != nil {
		return nil, err
	}
	if document.value == nil || document.value == core.Undefined {
		return core.NewObject(), nil
	}
	if document.object == nil {
		return nil, fmt.Errorf("Redocly configuration must be an object: %s", source)
	}
	result := core.NewObject()
	if extends, ok := document.object.Get("extends").([]any); ok {
		for _, value := range extends {
			name, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("Configuration format not detected in extends: values must be strings.")
			}
			if builtinPreset(name) {
				continue
			}
			if !isDocumentExtension(name) && !isHTTP(name) && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "/") {
				if strings.Contains(name, "/") {
					return nil, fmt.Errorf("unsupported Redocly plugin preset %q", name)
				}
				return nil, fmt.Errorf("Invalid config %s: there is no such built-in config.", name)
			}
			ref, e := canonicalSource(source, name)
			if e != nil {
				return nil, e
			}
			if !isHTTP(ref) {
				if _, e := os.Stat(ref); os.IsNotExist(e) {
					continue
				}
			}
			parent, e := loadConfigAt(ref, active)
			if e != nil {
				return nil, e
			}
			mergeConfig(result, parent)
		}
	} else if document.object.Has("extends") && document.object.Get("extends") != nil {
		return nil, fmt.Errorf("config?.extends?.some is not a function")
	}
	mergeConfig(result, document.object)
	return result, nil
}
func builtinPreset(name string) bool {
	switch name {
	case "recommended", "recommended-strict", "minimal", "spec", "all", "diff-recommended":
		return true
	}
	return false
}
func mergeConfig(dst, src *core.Object) {
	for _, key := range src.Keys() {
		if key == "extends" {
			continue
		}
		value := src.Get(key)
		if incoming, ok := value.(*core.Object); ok {
			if existing, ok := dst.Get(key).(*core.Object); ok {
				mergeConfig(existing, incoming)
				continue
			}
		}
		dst.Set(key, value)
	}
}
func resolverOptions(config *core.Object) Options {
	options := Options{}
	resolve, _ := config.Get("resolve").(*core.Object)
	if resolve == nil {
		return options
	}
	options.DoNotResolveExamples, _ = resolve.Get("doNotResolveExamples").(bool)
	httpConfig, _ := resolve.Get("http").(*core.Object)
	if httpConfig == nil {
		return options
	}
	headers, _ := httpConfig.Get("headers").([]any)
	for _, value := range headers {
		header, ok := value.(*core.Object)
		if !ok {
			continue
		}
		name, _ := header.Get("name").(string)
		matches, _ := header.Get("matches").(string)
		literal, _ := header.Get("value").(string)
		env, _ := header.Get("envVariable").(string)
		if name != "" && matches != "" {
			options.Headers = append(options.Headers, Header{Name: name, Matches: matches, Value: literal, EnvVariable: env})
		}
	}
	return options
}
func matchHeader(ref, pattern string) bool {
	if !isHTTP(pattern) {
		ref = strings.TrimPrefix(strings.TrimPrefix(ref, "https://"), "http://")
	}
	ok, _ := doublestar.Match(pattern, ref)
	return ok
}

func ensureSupportedBundleConfig(config *core.Object, version string) error {
	if values, ok := config.Get("plugins").([]any); ok && len(values) > 0 {
		return fmt.Errorf("Redocly executable plugins are unsupported by the native bundler")
	}
	prefix := "oas3_0"
	if strings.HasPrefix(version, "3.1") {
		prefix = "oas3_1"
	} else if strings.HasPrefix(version, "3.2") {
		prefix = "oas3_2"
	} else if strings.HasPrefix(version, "2.") {
		prefix = "oas2"
	}
	// Configured preprocessors and decorators can change the bundled data. Never
	// silently omit transformations that the native implementation cannot execute.
	for _, category := range []string{"Preprocessors", "Decorators"} {
		settings := core.NewObject()
		for _, key := range []string{strings.ToLower(category), prefix + category} {
			if rules, ok := config.Get(key).(*core.Object); ok {
				for _, name := range rules.Keys() {
					settings.Set(name, rules.Get(name))
				}
			}
		}
		for _, name := range settings.Keys() {
			value := settings.Get(name)
			if value == "off" || value == false {
				continue
			}
			if object, ok := value.(*core.Object); ok && object.Get("severity") == "off" {
				continue
			}
			return fmt.Errorf("Redocly %s %q is unsupported by the native bundler", strings.ToLower(category), name)
		}
	}
	return nil
}
