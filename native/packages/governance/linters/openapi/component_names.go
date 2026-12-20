// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"slices"
	"strings"
)

const uniqueComponentRule = "component-name-unique"

var uniqueComponentCategories = map[string]string{
	"Schema": "schemas", "Parameter": "parameters",
	"Response": "responses", "RequestBody": "requestBodies",
}

type componentNameKey struct {
	kind string
	name string
}

type componentNameDefinition struct {
	absolute string
	reportAt location
}

type componentNameGroup struct {
	key         componentNameKey
	definitions []componentNameDefinition
}

type uniqueComponents struct {
	groups       []*componentNameGroup
	byName       map[componentNameKey]*componentNameGroup
	withoutTitle []location
}

func (at location) absolutePointer() string {
	if at.pointer == "#/" {
		return at.source
	}
	return at.source + at.pointer
}

func componentNameFromLocation(at location) string {
	parts := strings.Split(at.absolutePointer(), "/")
	name := parts[len(parts)-1]
	if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") {
		name = name[:strings.LastIndexByte(name, '.')]
	}
	return name
}

func jsWhitespace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\v', '\f', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func componentTitleName(title string) string {
	parts := strings.FieldsFunc(title, jsWhitespace)
	for i, part := range parts {
		if part[0] >= 'a' && part[0] <= 'z' {
			parts[i] = strings.ToUpper(part[:1]) + part[1:]
		}
	}
	var name strings.Builder
	for _, r := range strings.Join(parts, "") {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_':
			name.WriteRune(r)
		case r > 0xffff:
			// JavaScript's non-Unicode regexp replaces each UTF-16 surrogate.
			name.WriteString("--")
		default:
			name.WriteByte('-')
		}
	}
	return name.String()
}

func (e *engine) uniqueComponentEnabled(kind string) bool {
	category := uniqueComponentCategories[kind]
	return e.enabled(uniqueComponentRule) && category != "" && e.option(uniqueComponentRule, category) != "off"
}

func (e *engine) usesTitleStrategy(kind string, target, raw location) bool {
	return kind == "Schema" && e.option(uniqueComponentRule, "strategy") == "title" &&
		(target.source != e.rootAt.source || raw.source != e.rootAt.source)
}

func (e *engine) addUniqueComponent(kind, name string, at, reportAt location) {
	key := componentNameKey{kind, name}
	if e.unique.byName == nil {
		e.unique.byName = make(map[componentNameKey]*componentNameGroup)
	}
	group := e.unique.byName[key]
	if group == nil {
		group = &componentNameGroup{key: key}
		e.unique.byName[key] = group
		e.unique.groups = append(e.unique.groups, group)
	}
	absolute := at.absolutePointer()
	if !slices.ContainsFunc(group.definitions, func(def componentNameDefinition) bool {
		return def.absolute == absolute
	}) {
		group.definitions = append(group.definitions, componentNameDefinition{absolute, reportAt})
	}
}

func (e *engine) uniqueNamedComponent(v *visit) {
	if v.parent == nil || !e.uniqueComponentEnabled(v.kind) || componentKinds[v.parent.kind] != uniqueComponentCategories[v.kind] {
		return
	}
	at := v.at
	name := componentNameFromLocation(at)
	if e.usesTitleStrategy(v.kind, at, at) {
		name = v.key
		at = v.parent.at.child(v.key)
	}
	e.addUniqueComponent(v.kind, name, at, at)
}

func (e *engine) uniqueReference(kind string, raw location, resolved resolvedReference) {
	if !e.uniqueComponentEnabled(kind) {
		return
	}
	target := resolved
	if len(resolved.chain) > 0 {
		target = resolved.chain[0]
	}
	if e.usesTitleStrategy(kind, target.at, raw) {
		title := strings.TrimFunc(str(obj(target.value).Get("title")), jsWhitespace)
		if title != "" {
			e.addUniqueComponent(kind, componentTitleName(title), target.at, target.at.child("title"))
			return
		}
		if !slices.Contains(e.unique.withoutTitle, target.at) {
			e.unique.withoutTitle = append(e.unique.withoutTitle, target.at)
		}
	} else {
		target = resolved
	}
	e.addUniqueComponent(kind, componentNameFromLocation(target.at), target.at, target.at)
}

func (e *engine) reportUniqueComponents() {
	for _, group := range e.unique.groups {
		if len(group.definitions) < 2 {
			continue
		}
		category := uniqueComponentCategories[group.key.kind]
		severity := str(e.option(uniqueComponentRule, category))
		for _, definition := range group.definitions {
			var others []string
			for _, other := range group.definitions {
				if other.absolute != definition.absolute {
					others = append(others, "- "+other.absolute)
				}
			}
			message := fmt.Sprintf("Component '%s/%s' is not unique. It is also defined at:\n%s", category, group.key.name, strings.Join(others, "\n"))
			e.reportSeverity(uniqueComponentRule, definition.reportAt, message, severity)
		}
	}
	for _, at := range e.unique.withoutTitle {
		e.reportSeverity(uniqueComponentRule, at, "Schema must define a `title` when using `strategy: title`. Bundling fails without it.", str(e.option(uniqueComponentRule, "schemas")))
	}
}
