// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var urlSafeID = regexp.MustCompile("^[A-Za-z0-9._~:/?#\\[\\]@!$&'()*+,;=-]*$")
var pathParameterPattern = regexp.MustCompile("\\{([a-zA-Z0-9_.-]+)\\}+")
var pathVariablePattern = regexp.MustCompile("\\{.+?\\}")
var wholePathVariable = regexp.MustCompile("^\\{.+?\\}$")

func (e *engine) operation(v *visit) {
	o := obj(v.value)
	id := str(o.Get("operationId"))
	if id != "" {
		if e.operationIDs[id] {
			key := id // Legacy Redocly reports use the duplicated value as the key.
			if e.workspaceDir != "" {
				key = "operationId"
			}
			e.report("operation-operationId-unique", v.at.child(key), "Every operation must have a unique `operationId`.")
		}
		e.operationIDs[id] = true
	}
	e.operationTagDefined(v)
	if id != "" && !urlSafeID.MatchString(id) {
		e.report("operation-operationId-url-safe", v.at.child("operationId"), "Operation `operationId` should not have URL invalid characters.")
	}
	if v.ancestor("PathItem") != nil {
		e.nonEmpty(v, "operation-operationId", "operationId")
	}
	e.nonEmpty(v, "operation-summary", "summary")
	e.nonEmpty(v, "operation-description", "description")
	e.operationSingularTag(v)
	if p := v.ancestor("PathItem"); p != nil && !truth(o.Get("security")) {
		exempt := false
		for _, option := range list(e.option("security-defined", "exceptions")) {
			exception := obj(option)
			if str(exception.Get("path")) != p.key {
				continue
			}
			methods := list(exception.Get("methods"))
			if !exception.Has("methods") || slices.ContainsFunc(methods, func(m any) bool { return strings.EqualFold(str(m), v.key) }) {
				exempt = true
			}
		}
		if !exempt {
			e.missingSecurity = append(e.missingSecurity, v.at)
		}
	}
}

func (e *engine) responses(v *visit) {
	codes := obj(v.value).Keys()
	hasCode := func(prefix string) bool {
		for _, code := range codes {
			if strings.HasPrefix(code, prefix) && responseCode.MatchString(code) {
				return true
			}
		}
		return false
	}
	if v.inPaths() || v.inWebhooks() && truth(e.option("operation-2xx-response", "validateWebhooks")) {
		if !hasCode("2") && (!slices.Contains(codes, "default") || truth(e.option("operation-2xx-response", "disallowDefault"))) {
			e.report("operation-2xx-response", v.at, "Operation must have at least one `2XX` response.")
		}
	}
	if !(v.inPaths() || v.inWebhooks() && truth(e.option("operation-4xx-response", "validateWebhooks"))) {
		return
	}
	op := v.ancestor("Operation")
	if op == nil {
		return
	}
	for _, m := range list(e.option("operation-4xx-response", "excludedMethods")) {
		if strings.EqualFold(str(m), op.key) {
			return
		}
	}
	if !hasCode("4") {
		e.report("operation-4xx-response", v.at, "Operation must have at least one `4XX` response.")
	}
}

func (e *engine) pathItem(v *visit) {
	if v.inPaths() && strings.Contains(v.key, "?") {
		e.report("path-not-include-query", v.at, "Don't put query string items in the path, they belong in parameters with `in: query`.")
	}
	if strings.HasSuffix(v.key, "/") && v.key != "/" {
		e.report("no-path-trailing-slash", v.raw, fmt.Sprintf("`%s` should not have a trailing slash.", v.key))
	}
	if strings.Contains(v.key, "{}") {
		e.report("path-declaration-must-exist", v.at, "Path parameter declarations must be non-empty. `{}` is invalid.")
	}

}

type parsedPath struct {
	path      string
	segments  []string
	variables []bool
	count     int
}

func parsePath(path string) parsedPath {
	segments := strings.Split(path, "/")
	variables := make([]bool, len(segments))
	count := 0
	for i, segment := range segments {
		variables[i] = wholePathVariable.MatchString(segment)
		if variables[i] {
			count++
		}
	}
	return parsedPath{path, segments, variables, count}
}

func ambiguous(a, b parsedPath) bool {
	if a.count != b.count || len(a.segments) != len(b.segments) {
		return false
	}
	for i, segment := range a.segments {
		if !a.variables[i] && !b.variables[i] && segment != b.segments[i] {
			return false
		}
	}
	return true
}

func (e *engine) paths(v *visit) {
	keys := obj(v.value).Keys()
	identities := map[string]string{}
	for _, key := range keys {
		id := pathVariablePattern.ReplaceAllString(key, "{VARIABLE}")
		if previous, exists := identities[id]; exists {
			e.report("no-identical-paths", v.at.child(key), fmt.Sprintf("The path already exists which differs only by path parameter name(s): `%s` and `%s`.", previous, key))
		} else {
			identities[id] = key
		}
	}
	var seen []parsedPath
	for _, key := range keys {
		parsed := parsePath(key)
		for _, other := range seen {
			if ambiguous(other, parsed) {
				e.report("no-ambiguous-paths", v.at.child(key), fmt.Sprintf("Paths should resolve unambiguously. Found two ambiguous paths: `%s` and `%s`.", other.path, key))
				break
			}
		}
		seen = append(seen, parsed)
	}
}

func templateParameters(path string) []string {
	var result []string
	for _, match := range pathParameterPattern.FindAllStringSubmatch(path, -1) {
		if !slices.Contains(result, match[1]) {
			result = append(result, match[1])
		}
	}
	return result
}

func (e *engine) parameter(v *visit) {
	path := v.ancestor("PathItem")
	parent := v.parent
	if path == nil || parent == nil || parent.parent == nil {
		return
	}
	owner := parent.parent
	o := obj(v.value)
	name, where := jsString(o.Get("name")), jsString(o.Get("in"))
	id := where + "___" + name
	seen := e.parameterIDs[owner.raw]
	if seen == nil {
		seen = map[string]bool{}
		e.parameterIDs[owner.raw] = seen
	}
	if seen[id] {
		message := fmt.Sprintf("Operations must have unique `name` + `in` parameters. Repeats of `in:%s` + `name:%s`.", where, name)
		if owner.kind == "PathItem" {
			message = fmt.Sprintf("Paths must have unique `name` + `in` parameters.\nRepeats of `in:%s` + `name:%s`.", where, name)
		}
		e.report("operation-parameters-unique", owner.at.child("parameters", v.key), message)
	}
	seen[id] = true
	if where == "path" && truth(o.Get("name")) && !slices.Contains(templateParameters(path.key), name) {
		e.reportPathParameter(v.at.child("name"), fmt.Sprintf("Path parameter `%s` is not used in the path `%s`.", name, path.key))
	}
}

func (e *engine) pathParameters(v *visit) {
	path := v.ancestor("PathItem")
	if path == nil {
		return
	}
	var depth int
	for parent := v.parent; parent != nil; parent = parent.parent {
		if parent.kind == "Callback" {
			depth++
		}
	}
	if depth >= 2 {
		if depth == 2 {
			e.reportPathParameter(v.at, "Maximum callback nesting depth (2) reached. Path parameter validation is limited beyond this depth to prevent infinite recursion.")
		}
		return
	}
	defined := map[string]bool{}
	for _, owner := range []*visit{path, v} {
		for i, p := range list(obj(owner.value).Get("parameters")) {
			resolved, _, err := e.resolveValue(owner.at.child("parameters", fmt.Sprint(i)), p)
			if err != nil {
				continue
			}
			o := obj(resolved)
			if str(o.Get("in")) == "path" {
				defined[str(o.Get("name"))] = true
			}
		}
	}
	for _, name := range templateParameters(path.key) {
		if !defined[name] {
			e.reportPathParameter(v.at.child("parameters"), fmt.Sprintf("The operation does not define the path parameter `{%s}` expected by path `%s`.", name, path.key))
		}
	}
}

func (e *engine) reportPathParameter(at location, message string) {
	e.report("path-parameters-defined", at, message)
	e.report("path-params-defined", at, message)
}
