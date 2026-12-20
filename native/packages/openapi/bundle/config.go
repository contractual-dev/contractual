// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/contractual-dev/contractual/native/packages/differs/core"
)

// ConfigLayer is an ordered governance configuration layer. A built-in preset
// has Preset set and Values nil; an authored layer has its canonical Source
// Pointer and Values, with the root authored layer last. Depth is its nesting level;
// root is 0 and extends entries are one level deeper.
type ConfigLayer struct {
	Source  string
	Pointer string
	Depth   int
	Preset  string
	Values  *core.Object
}

// ConfigLayers discovers the CWD redocly.yaml when path is empty. The layers
// preserve extends order, including repeated preset applications and source
// identities. The pinned resolver omits unresolved inherited documents and
// active cycle edges, but a failure to read the root config is an error.
func ConfigLayers(path string) ([]ConfigLayer, error) {
	return ConfigLayersWithOptions(path, Options{})
}

// ConfigLayersWithOptions allows injection of the HTTP client for config
// resolution (e.g. a custom transport or timeout). Non-nil explicitly supplied
// Headers override the root's fetch settings, as a supplied Redocly resolver
// does. A nil Headers slice uses only the root config's resolve.http.headers.
func ConfigLayersWithOptions(path string, options Options) ([]ConfigLayer, error) {
	if path == "" {
		path = "redocly.yaml"
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if err := rejectDefaultPlugin("."); err != nil {
				return nil, err
			}
			return []ConfigLayer{{Preset: "recommended"}, {Preset: "diff-recommended"}}, nil
		} else if err != nil {
			return nil, err
		}
	}
	source, err := canonicalSource("", path)
	if err != nil {
		return nil, err
	}
	if !isHTTP(source) {
		if err := rejectDefaultPlugin(filepath.Dir(source)); err != nil {
			return nil, err
		}
	}
	loader := &documentLoader{docs: map[string]loadedDocument{}, failures: map[string]error{}, options: options}
	document, err := loader.load(source, true)
	if err != nil {
		return nil, err
	}
	root := document.object
	if root == nil {
		root = core.NewObject()
	}
	rootOptions := ResolverOptions(root)
	rootOptions.HTTPClient = options.HTTPClient
	if options.Headers != nil {
		rootOptions.Headers = options.Headers
	}
	loader.options = rootOptions
	graph := configGraph{loader: loader, active: map[string]bool{}}
	if err := graph.visit(source, "#/", root, 0); err != nil {
		return nil, err
	}
	return graph.layers, nil
}

type configGraph struct {
	loader *documentLoader
	active map[string]bool
	layers []ConfigLayer
}

func (g *configGraph) visit(source, pointer string, config *core.Object, depth int) error {
	id := source + "\x00" + pointer
	if g.active[id] {
		return nil
	}
	g.active[id] = true
	defer delete(g.active, id)
	if extends, ok := config.Get("extends").([]any); ok {
		for _, value := range extends {
			name, ok := value.(string)
			if !ok {
				if depth == 0 {
					return fmt.Errorf("Configuration format not detected in extends: values must be strings.")
				}
				return fmt.Errorf("ref.startsWith is not a function")
			}
			if name == "" {
				continue
			}
			if builtinPreset(name) {
				g.layers = append(g.layers, ConfigLayer{Source: source, Pointer: pointer, Depth: depth + 1, Preset: name})
				continue
			}
			// Recheck presets are ignored by pinned Redocly without that optional plugin.
			if strings.HasPrefix(name, "recheck/") {
				continue
			}
			if !isConfigRef(name) {
				if strings.Contains(name, "/") {
					return fmt.Errorf("unsupported Redocly plugin preset %q", name)
				}
				return fmt.Errorf("Invalid config %s: there is no such built-in config.", name)
			}
			target, err := g.loader.resolve(name, source, map[string]bool{})
			if err != nil || g.active[target.Source+"\x00"+target.Pointer] {
				continue
			}
			object, ok := target.Value.(*core.Object)
			if !ok {
				if core.Truthy(target.Value) {
					return fmt.Errorf("ref.startsWith is not a function")
				}
				continue
			}
			if err := g.visit(target.Source, target.Pointer, object, depth+1); err != nil {
				return err
			}
		}
	} else if config.Has("extends") && config.Get("extends") != nil {
		if depth == 0 {
			return fmt.Errorf("config?.extends?.some is not a function")
		}
		return fmt.Errorf("ref.startsWith is not a function")
	}
	// The pinned config API loads API alias/scorecard governance references,
	// even though Contractual's normal lint/bundle calls never select an alias.
	// Validate those isolated graphs with the same request cache, without
	// merging their rule settings into the root configuration.
	if err := g.visitScopedConfigs(source, pointer, config); err != nil {
		return err
	}
	g.layers = append(g.layers, ConfigLayer{Source: source, Pointer: pointer, Depth: depth, Values: config})
	return nil
}
func (g *configGraph) visitScopedConfigs(source, pointer string, config *core.Object) error {
	if apis, ok := config.Get("apis").(*core.Object); ok {
		for _, name := range apis.Keys() {
			if alias, ok := apis.Get(name).(*core.Object); ok {
				if err := g.visitScope(source, appendPointer(appendPointer(pointer, "apis"), name), alias); err != nil {
					return err
				}
			}
		}
	}
	for _, key := range []string{"scorecardClassic", "scorecard"} {
		if scorecard, ok := config.Get(key).(*core.Object); ok {
			if levels, ok := scorecard.Get("levels").([]any); ok {
				for index, value := range levels {
					if level, ok := value.(*core.Object); ok {
						if err := g.visitScope(source, appendPointer(appendPointer(appendPointer(pointer, key), "levels"), strconv.Itoa(index)), level); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	return nil
}
func (g *configGraph) visitScope(source, pointer string, config *core.Object) error {
	scoped := configGraph{loader: g.loader, active: g.active}
	if err := scoped.visit(source, pointer, config, 0); err != nil {
		return err
	}
	for _, layer := range scoped.layers {
		if layer.Values != nil {
			if err := checkPluginDeclarations(layer.Values); err != nil {
				return err
			}
		}
	}
	return nil
}
func isConfigRef(name string) bool {
	if isHTTP(name) || strings.HasPrefix(name, "file://") || strings.HasPrefix(name, "data:") {
		return true
	}
	return filepath.Ext(name) != ""
}
func builtinPreset(name string) bool {
	switch name {
	case "recommended", "recommended-strict", "minimal", "spec", "all", "diff-recommended":
		return true
	}
	return false
}
func rejectDefaultPlugin(dir string) error {
	for _, name := range []string{"plugin.js", "plugin.cjs", "plugin.mjs"} {
		path := filepath.Join(dir, "@theme", name)
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("Redocly executable plugins are unsupported by the native bundler: %s", path)
		}
	}
	return nil
}

// ConfigResolverOptions reads only the root authored layer's resolver options.
// The pinned Redocly extends merger inherits governance, not resolve options.
func ConfigResolverOptions(layers []ConfigLayer) Options {
	for i := len(layers) - 1; i >= 0; i-- {
		if layers[i].Values != nil {
			return ResolverOptions(layers[i].Values)
		}
	}
	return Options{}
}
func loadResolverOptions() (Options, error) {
	layers, err := ConfigLayers("")
	if err != nil {
		return Options{}, err
	}
	return ConfigResolverOptions(layers), nil
}

func loadConfig() (*core.Object, error) {
	layers, err := ConfigLayers("")
	if err != nil {
		return nil, err
	}
	return mergeBundleConfig(layers)
}
func mergeBundleConfig(layers []ConfigLayer) (*core.Object, error) {
	result := core.NewObject()
	if len(layers) > 0 && layers[len(layers)-1].Values != nil {
		result = cloneValue(layers[len(layers)-1].Values).(*core.Object)
		result.Delete("extends")
	}
	// Plugins are collected by Redocly at every authored config layer before
	// applying overrides, including nested API aliases. Refuse executable entry
	// points even when a later layer would replace their declaration.
	for _, layer := range layers {
		if layer.Values != nil {
			if err := checkPluginDeclarations(layer.Values); err != nil {
				return nil, err
			}
		}
	}
	// Only governance sections are inherited by mergeExtends. Collapse each
	// nested extends array before its parent consumes that result. In particular,
	// the flattened global settings of an inherited config can override its own
	// version-specific settings when merged at a later level.
	merged := collapseTransforms(layers)
	for _, key := range transformKeys() {
		if value, ok := merged.Lookup(key); ok {
			result.Set(key, value)
		} else {
			result.Delete(key)
		}
	}
	return result, nil
}

// ValidateConfigLayers checks the executable extension boundary after
// inheritance for the selected OpenAPI version, without evaluating any plugins.
func ValidateConfigLayers(layers []ConfigLayer, version string) error {
	config, err := mergeBundleConfig(layers)
	if err != nil {
		return err
	}
	return ensureSupportedBundleConfig(config, version)
}

type transformLayer struct {
	depth  int
	values *core.Object
}

func collapseTransforms(layers []ConfigLayer) *core.Object {
	stack := []transformLayer{}
	for _, layer := range layers {
		first := len(stack)
		for first > 0 && stack[first-1].depth > layer.Depth {
			first--
		}
		values := layer.Values
		if values == nil {
			values = core.NewObject()
		}
		if core.Truthy(values.Get("extends")) {
			inputs := make([]*core.Object, 0, len(stack)-first+1)
			for _, child := range stack[first:] {
				inputs = append(inputs, child.values)
			}
			inputs = append(inputs, values)
			values = mergeTransformSections(inputs)
		}
		stack = append(stack[:first], transformLayer{depth: layer.Depth, values: values})
	}
	if len(stack) == 1 {
		return stack[0].values
	}
	// A missing root config supplies the two default preset layers at depth zero.
	inputs := make([]*core.Object, len(stack))
	for i, layer := range stack {
		inputs[i] = layer.values
	}
	return mergeTransformSections(inputs)
}
func transformKeys() []string {
	result := []string{}
	for _, category := range []string{"Preprocessors", "Decorators"} {
		result = append(result, strings.ToLower(category))
		for _, prefix := range []string{"oas2", "oas3_0", "oas3_1", "oas3_2"} {
			result = append(result, prefix+category)
		}
	}
	return result
}
func mergeTransformSections(inputs []*core.Object) *core.Object {
	result := core.NewObject()
	for _, category := range []string{"Preprocessors", "Decorators"} {
		globalKey := strings.ToLower(category)
		global := core.NewObject()
		result.Set(globalKey, global)
		sections := []string{}
		for _, prefix := range []string{"oas2", "oas3_0", "oas3_1", "oas3_2"} {
			key := prefix + category
			sections = append(sections, key)
			result.Set(key, core.NewObject())
		}
		for _, input := range inputs {
			globalValues, _ := input.Get(globalKey).(*core.Object)
			mergeSettings(global, globalValues, false)
			for _, key := range sections {
				section := result.Get(key).(*core.Object)
				versionValues, _ := input.Get(key).(*core.Object)
				mergeSettings(section, versionValues, false)
				mergeSettings(section, globalValues, true)
			}
		}
	}
	return result
}
func mergeSettings(dst, src *core.Object, existingOnly bool) {
	if src == nil {
		return
	}
	for _, key := range src.Keys() {
		if existingOnly && !dst.Has(key) {
			continue
		}
		value := src.Get(key)
		if old, ok := dst.Get(key).(*core.Object); ok {
			if severity, ok := value.(string); ok {
				old = cloneValue(old).(*core.Object)
				old.Set("severity", severity)
				dst.Set(key, old)
				continue
			}
		}
		dst.Set(key, cloneValue(value))
	}
}
func checkPluginDeclarations(config *core.Object) error {
	if config.Has("$ref") {
		return fmt.Errorf("Redocly configuration-object $ref is unsupported by the native bundler")
	}
	if value, ok := config.Lookup("plugins"); ok && core.Truthy(value) {
		if values, ok := value.([]any); !ok || len(values) > 0 {
			return fmt.Errorf("Redocly executable plugins are unsupported by the native bundler")
		}
	}
	if apis, ok := config.Get("apis").(*core.Object); ok {
		for _, name := range apis.Keys() {
			if alias, ok := apis.Get(name).(*core.Object); ok {
				if err := checkPluginDeclarations(alias); err != nil {
					return err
				}

			}
		}
	}
	for _, key := range []string{"scorecardClassic", "scorecard"} {
		if scorecard, ok := config.Get(key).(*core.Object); ok {
			if levels, ok := scorecard.Get("levels").([]any); ok {
				for _, value := range levels {
					if level, ok := value.(*core.Object); ok {
						if err := checkPluginDeclarations(level); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	return nil
}

// ResolverOptions converts an authored root config into document resolver settings.
func ResolverOptions(config *core.Object) Options {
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
