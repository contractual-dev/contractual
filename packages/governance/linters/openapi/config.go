// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/contractual-dev/contractual/packages/openapi/bundle"
)

type ruleSetting struct {
	Severity string
	Message  string
	Options  map[string]any
}

type settings map[string]ruleSetting

//go:embed presets.json
var presetData []byte

var presets = loadPresets()

func loadPresets() map[string]map[string]map[string]any {
	var result map[string]map[string]map[string]any
	if err := json.Unmarshal(presetData, &result); err != nil {
		panic(err)
	}
	return result
}

type config struct {
	workspaceDir    string
	global          settings
	versions        map[string]settings
	resolverOptions bundle.Options
	layers          []bundle.ConfigLayer
}

func newConfig() *config {
	return &config{global: make(settings), versions: map[string]settings{"3.0": make(settings), "3.1": make(settings)}}
}

func (c *config) forDraft(draft string) settings {
	result := make(settings)
	for key, value := range c.global {
		result[key] = value
	}
	for key, value := range c.versions[draft] {
		result[key] = value
	}
	return result
}

func readSetting(value any) (ruleSetting, error) {
	if severity, ok := value.(string); ok {
		if severity != "off" && severity != "warn" && severity != "error" {
			return ruleSetting{}, fmt.Errorf("invalid rule severity %q", severity)
		}
		return ruleSetting{Severity: severity}, nil
	}
	if o := obj(value); o != nil {
		severity := str(o.Get("severity"))
		if severity == "" {
			severity = "error"
		}
		r, err := readSetting(severity)
		if err != nil {
			return r, err
		}
		r.Message = str(o.Get("message"))
		r.Options = make(map[string]any)
		for _, key := range o.Keys() {
			r.Options[key] = o.Get(key)
		}
		return r, nil
	}
	return ruleSetting{}, fmt.Errorf("invalid rule setting %v", value)
}

func readSettings(values any) (settings, error) {
	result := make(settings)
	o := obj(values)
	if o == nil {
		if values != nil && truth(values) {
			return nil, fmt.Errorf("Redocly rules must be an object")
		}
		return result, nil
	}
	for _, rule := range o.Keys() {
		setting, err := readSetting(o.Get(rule))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rule, err)
		}
		result[rule] = setting
	}
	return result, nil
}

func mergeSettings(target, source settings, existingOnly bool) {
	for rule, setting := range source {
		old, exists := target[rule]
		if existingOnly && !exists {
			continue
		}
		if exists && setting.Options == nil && old.Options != nil {
			// Severity-only string overrides retain the previous object.
			// Object overrides replace its options and message.
			setting.Options = old.Options
			setting.Message = old.Message
		}
		target[rule] = setting
	}
}

func decodeConfigLayer(value any) (*config, error) {
	o := obj(value)
	if o == nil {
		return nil, fmt.Errorf("expected Redocly config object")
	}
	c := newConfig()
	var err error
	if c.global, err = readSettings(o.Get("rules")); err != nil {
		return nil, err
	}
	for _, draft := range []string{"3.0", "3.1"} {
		key := "oas" + strings.ReplaceAll(draft, ".", "_") + "Rules"
		if c.versions[draft], err = readSettings(o.Get(key)); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func presetConfig(name string) (*config, error) {
	preset, ok := presets[name]
	if !ok {
		return nil, fmt.Errorf("Invalid config %s: there is no such built-in config.", name)
	}
	value := make(map[string]any, len(preset))
	for key, rules := range preset {
		value[key] = rules
	}
	return decodeConfigLayer(value)
}

func (c *config) mergeResolved(source *config) {
	mergeSettings(c.global, source.global, false)
	for _, draft := range []string{"3.0", "3.1"} {
		mergeSettings(c.versions[draft], source.versions[draft], false)
		mergeSettings(c.versions[draft], source.global, true)
	}
}

// mergeConfigRules reproduces Redocly's recursive mergeExtends. Inherited
// configs are merged into complete intermediate configs, then those
// intermediates are applied to their parent. Global settings in an
// intermediate config can override its version-specific rules when inherited.
func mergeConfigRules(layers []bundle.ConfigLayer) (*config, error) {
	type pending struct {
		depth  int
		config *config
	}
	var stack []pending
	for _, layer := range layers {
		var current *config
		var err error
		if layer.Preset != "" {
			current, err = presetConfig(layer.Preset)
		} else {
			current, err = decodeConfigLayer(layer.Values)
		}
		if err != nil {
			return nil, err
		}
		if layer.Values != nil && truth(layer.Values.Get("extends")) {
			first := len(stack)
			for first > 0 && stack[first-1].depth > layer.Depth {
				first--
			}
			merged := newConfig()
			for _, child := range stack[first:] {
				merged.mergeResolved(child.config)
			}
			merged.mergeResolved(current)
			stack = stack[:first]
			current = merged
		}
		stack = append(stack, pending{layer.Depth, current})
	}
	if len(stack) == 1 {
		return stack[0].config, nil
	}
	// When no authored config exists, the built-in default contains two
	// top-level preset layers, which are merged in declaration order.
	result := newConfig()
	for _, entry := range stack {
		result.mergeResolved(entry.config)
	}
	return result, nil
}

func loadConfig() (*config, error) {
	layers, err := bundle.ConfigLayers("")
	if err != nil {
		if strings.Contains(err.Error(), "executable plugins") || strings.Contains(err.Error(), "plugin preset") {
			return nil, executableConfigError(err)
		}
		return nil, err
	}
	c, err := mergeConfigRules(layers)
	if err != nil {
		return nil, err
	}
	// Redocly's resolve settings are taken only from the root authored
	// config. Share the already-loaded configuration with the spec resolver.
	c.resolverOptions = bundle.ConfigResolverOptions(layers)
	c.layers = layers
	return c, nil
}

func validateSettings(draft string, rules settings) error {
	keys := make([]string, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	recommended := presets["recommended"]
	for _, key := range keys {
		setting := rules[key]
		if setting.Severity == "off" {
			continue
		}
		_, known30 := recommended["oas3_0Rules"][key]
		_, known31 := recommended["oas3_1Rules"][key]
		if !known30 && !known31 && key != "struct" && key != "no-unresolved-refs" {
			return fmt.Errorf("native OpenAPI lint does not support Redocly rule %q for OpenAPI %s", key, draft)
		}
		switch key {
		case "request-mime-type", "response-mime-type":
			if list(setting.Options["allowedValues"]) == nil {
				return fmt.Errorf("Parameter \"allowedValues\" is not provided for \"%s\" rule", key)
			}
		case "path-http-verbs-order":
			if value, exists := setting.Options["order"]; exists && valueType(value) != "array" {
				return fmt.Errorf("path-http-verbs-order `order` option must be an array")
			}
		}
	}
	return nil
}

func executableConfigError(err error) error {
	return fmt.Errorf("%w. Configure a custom lint command in contractual.yaml (contracts[].lint with the {spec} placeholder) to run an external linter.", err)
}
