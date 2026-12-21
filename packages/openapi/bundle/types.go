// SPDX-License-Identifier: Apache-2.0

package bundle

// nodeKind describes OpenAPI authored positions rather than the shape of a
// reference target. A schema may be a boolean, while a response is an object.
type nodeKind string

const (
	rootKind          nodeKind = "root"
	pathsKind         nodeKind = "paths"
	pathKind          nodeKind = "path"
	operationKind     nodeKind = "operation"
	componentsKind    nodeKind = "components"
	schemaKind        nodeKind = "schema"
	parameterKind     nodeKind = "parameter"
	responseKind      nodeKind = "response"
	requestKind       nodeKind = "requestBody"
	headerKind        nodeKind = "header"
	exampleKind       nodeKind = "example"
	linkKind          nodeKind = "link"
	callbackKind      nodeKind = "callback"
	securityKind      nodeKind = "securityScheme"
	mediaMapKind      nodeKind = "mediaTypes"
	mediaKind         nodeKind = "media"
	encodingKind      nodeKind = "encoding"
	discriminatorKind nodeKind = "discriminator"
	mappingKind       nodeKind = "discriminatorMapping"
	scalarKind        nodeKind = "scalar"
	exampleValueKind  nodeKind = "exampleValue"
	unknownKind       nodeKind = "unknown"
	literalKind       nodeKind = "literal"
)

func mapKind(child nodeKind) nodeKind   { return nodeKind("map:" + string(child)) }
func arrayKind(child nodeKind) nodeKind { return nodeKind("array:" + string(child)) }
func (k nodeKind) componentGroup() string {
	switch k {
	case schemaKind:
		return "schemas"
	case parameterKind:
		return "parameters"
	case responseKind:
		return "responses"
	case requestKind:
		return "requestBodies"
	case headerKind:
		return "headers"
	case exampleKind:
		return "examples"
	case linkKind:
		return "links"
	case callbackKind:
		return "callbacks"
	case mediaMapKind:
		return "mediaTypes"
	}
	return ""
}
func method(key string) bool {
	switch key {
	case "get", "put", "post", "delete", "options", "head", "patch", "trace", "query":
		return true
	}
	return false
}
func childKind(kind nodeKind, key string) nodeKind {
	if len(kind) > 4 && kind[:4] == "map:" {
		return nodeKind(kind[4:])
	}
	if kind == literalKind {
		return literalKind
	}
	switch kind {
	case rootKind:
		switch key {
		case "paths", "webhooks":
			return pathsKind
		case "components":
			return componentsKind
		case "definitions":
			return mapKind(schemaKind)
		case "parameters":
			return mapKind(parameterKind)
		case "responses":
			return mapKind(responseKind)
		}
	case pathsKind:
		return pathKind
	case pathKind:
		if method(key) {
			return operationKind
		}
		if key == "parameters" {
			return arrayKind(parameterKind)
		}
	case operationKind:
		switch key {
		case "parameters":
			return arrayKind(parameterKind)
		case "requestBody":
			return requestKind
		case "responses":
			return mapKind(responseKind)
		case "callbacks":
			return mapKind(callbackKind)
		}
	case componentsKind:
		switch key {
		case "schemas":
			return mapKind(schemaKind)
		case "parameters":
			return mapKind(parameterKind)
		case "responses":
			return mapKind(responseKind)
		case "requestBodies":
			return mapKind(requestKind)
		case "headers":
			return mapKind(headerKind)
		case "examples":
			return mapKind(exampleKind)
		case "links":
			return mapKind(linkKind)
		case "callbacks":
			return mapKind(callbackKind)
		case "securitySchemes":
			return mapKind(securityKind)
		case "pathItems":
			return mapKind(pathKind)
		case "mediaTypes":
			return mapKind(mediaKind)
		}
	case schemaKind:
		switch key {
		case "properties", "patternProperties", "$defs", "definitions", "dependentSchemas":
			return mapKind(schemaKind)
		case "oneOf", "anyOf", "allOf", "prefixItems":
			return arrayKind(schemaKind)
		case "items", "additionalItems", "additionalProperties", "unevaluatedProperties", "unevaluatedItems", "contains", "propertyNames", "not", "if", "then", "else", "contentSchema":
			return schemaKind
		case "discriminator":
			return discriminatorKind
		case "example":
			return exampleValueKind
		case "enum", "const", "default", "examples":
			return literalKind
		}
	case parameterKind, headerKind:
		switch key {
		case "schema":
			return schemaKind
		case "content":
			return mediaMapKind
		case "examples":
			return mapKind(exampleKind)
		case "example":
			return exampleValueKind
		case "items":
			return schemaKind
		}
	case responseKind:
		switch key {
		case "schema":
			return schemaKind
		case "content":
			return mediaMapKind
		case "headers":
			return mapKind(headerKind)
		case "links":
			return mapKind(linkKind)
		case "examples":
			return literalKind
		}
	case requestKind:
		if key == "content" {
			return mediaMapKind
		}
	case mediaMapKind:
		return mediaKind
	case mediaKind:
		switch key {
		case "schema", "itemSchema":
			return schemaKind
		case "encoding", "itemEncoding":
			return mapKind(encodingKind)
		case "examples":
			return mapKind(exampleKind)
		case "example":
			return exampleValueKind
		}
	case encodingKind:
		if key == "headers" {
			return mapKind(headerKind)
		}
	case exampleKind:
		if key == "value" {
			return exampleValueKind
		}
	case callbackKind:
		return pathKind
	case discriminatorKind:
		if key == "mapping" {
			return mappingKind
		}
	case mappingKind:
		return scalarKind
	case securityKind:
		return literalKind
	}
	if key == "example" || key == "default" || key == "enum" || key == "const" {
		return literalKind
	}
	return unknownKind
}
func itemKind(kind nodeKind) nodeKind {
	if len(kind) > 6 && kind[:6] == "array:" {
		return nodeKind(kind[6:])
	}
	if kind == schemaKind {
		return schemaKind
	}
	if kind == literalKind {
		return literalKind
	}
	return unknownKind
}
