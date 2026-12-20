// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/contractual-dev/contractual/native/packages/openapi/bundle"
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
	global               settings
	versions             map[string]settings
	doNotResolveExamples bool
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

func mergeSettings(target settings, values any, existingOnly bool) error {
	o := obj(values)
	if o == nil {
		if values != nil && truth(values) {
			return fmt.Errorf("Redocly rules must be an object")
		}
		return nil
	}
	for _, rule := range o.Keys() {
		if _, exists := target[rule]; existingOnly && !exists {
			continue
		}
		setting, err := readSetting(o.Get(rule))
		if err != nil {
			return fmt.Errorf("%s: %w", rule, err)
		}
		if old, exists := target[rule]; exists && obj(o.Get(rule)) == nil && old.Options != nil {
			// Redocly preserves inherited object options on severity-only
			// string overrides. Object overrides replace the configuration.
			setting.Options = old.Options
			setting.Message = old.Message
		}
		target[rule] = setting
	}
	return nil
}

func (c *config) merge(value any) error {
	o := obj(value)
	if o == nil {
		return fmt.Errorf("expected Redocly config object")
	}
	for _, key := range o.Keys() {
		v := o.Get(key)
		if (key == "plugins" && (len(list(v)) > 0 || (truth(v) && valueType(v) != "array"))) ||
			((strings.HasSuffix(key, "Preprocessors") || strings.HasSuffix(key, "Decorators") || key == "preprocessors" || key == "decorators") && activeTransforms(v)) {
			return fmt.Errorf("native OpenAPI lint does not support Redocly configuration %q", key)
		}
	}
	for _, alias := range obj(o.Get("apis")).Keys() {
		aliasConfig := obj(obj(o.Get("apis")).Get(alias))
		if len(list(aliasConfig.Get("plugins"))) > 0 {
			return fmt.Errorf("native OpenAPI lint does not support Redocly JavaScript plugins in API alias %q", alias)
		}
		for _, name := range list(aliasConfig.Get("extends")) {
			if _, ok := presets[str(name)]; !ok {
				return fmt.Errorf("native OpenAPI lint does not support alias-specific external extends %q", str(name))
			}
		}
	}
	if resolve := obj(o.Get("resolve")); resolve.Has("doNotResolveExamples") {
		c.doNotResolveExamples = truth(resolve.Get("doNotResolveExamples"))
	}
	if err := mergeSettings(c.global, o.Get("rules"), false); err != nil {
		return err
	}
	for _, draft := range []string{"3.0", "3.1"} {
		key := "oas" + strings.ReplaceAll(draft, ".", "_") + "Rules"
		if err := mergeSettings(c.versions[draft], o.Get(key), false); err != nil {
			return err
		}
		if err := mergeSettings(c.versions[draft], o.Get("rules"), true); err != nil {
			return err
		}
	}
	return nil
}

func (c *config) extend(name, base string, stack map[string]bool) error {
	if preset, ok := presets[name]; ok {
		p := map[string]any{}
		for key, v := range preset {
			p[key] = v
		}
		return c.merge(p)
	}
	if name == "" {
		return nil
	}
	if strings.Contains(name, "://") {
		return fmt.Errorf("native OpenAPI lint does not support remote Redocly extends %q", name)
	}
	if filepath.Ext(name) == "" {
		if strings.Contains(name, "/") {
			return fmt.Errorf("native OpenAPI lint does not support plugin preset %q", name)
		}
		return fmt.Errorf("Invalid config %s: there is no such built-in config.", name)
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(base, name)
	}
	err := c.read(name, stack)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (c *config) read(path string, stack map[string]bool) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if stack[path] {
		return fmt.Errorf("circular Redocly config extends: %s", path)
	}
	stack[path] = true
	defer delete(stack, path)
	value, err := bundle.Read(path)
	if err != nil {
		return parseFileError(path, err)
	}
	o := obj(value)
	if value == nil || valueType(value) == "undefined" {
		return nil
	}
	if o == nil {
		return fmt.Errorf("expected Redocly config object")
	}
	if truth(o.Get("extends")) && valueType(o.Get("extends")) != "array" {
		return fmt.Errorf("config?.extends?.some is not a function")
	}
	for _, name := range list(o.Get("extends")) {
		extension, ok := name.(string)
		if !ok {
			return fmt.Errorf("Configuration format not detected in extends: values must be strings.")
		}
		if err := c.extend(extension, filepath.Dir(path), stack); err != nil {
			return err
		}
	}
	return c.merge(o)
}

func loadConfig() (*config, error) {
	c := newConfig()
	// The pinned API discovers redocly.yaml in the process working directory.
	// Ignore files mark issues in Redocly but Contractual retains those issues.
	for _, name := range []string{"@theme/plugin.js", "@theme/plugin.cjs", "@theme/plugin.mjs"} {
		if _, err := os.Stat(name); err == nil {
			return nil, fmt.Errorf("native OpenAPI lint does not support JavaScript plugin %s", name)
		}
	}
	if _, err := os.Stat("redocly.yaml"); errors.Is(err, os.ErrNotExist) {
		if err := c.extend("recommended", ".", nil); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if err := c.read("redocly.yaml", make(map[string]bool)); err != nil {
		return nil, err
	}
	return c, nil
}

// The two configured-off rules below require additional behavior (English
// inflection and component naming strategy). Reject an explicit enablement so
// there is no false impression that the configured rule ran.
var unsupportedRules = []string{"component-name-unique", "path-segment-plural"}

func validateSettings(draft string, rules settings) error {
	keys := make([]string, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	recommended := presets["recommended"]["oas"+strings.ReplaceAll(draft, ".", "_")+"Rules"]
	for _, key := range keys {
		setting := rules[key]
		if setting.Severity == "off" {
			continue
		}
		if slices.Contains(unsupportedRules, key) {
			return fmt.Errorf("native OpenAPI lint does not support Redocly rule %q", key)
		}
		_, known := recommended[key]
		if !known && key != "struct" && key != "no-unresolved-refs" {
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

func activeTransforms(value any) bool {
	o := obj(value)
	for _, key := range o.Keys() {
		setting := o.Get(key)
		if setting == "off" || setting == false || obj(setting).Get("severity") == "off" {
			continue
		}
		return true
	}
	return false
}
