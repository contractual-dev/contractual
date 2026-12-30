// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/types"
	validator "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// RequirementEvidence describes contract semantics, never observed traffic.
// A demonstrated finding includes a synthetic example, even if it is {}.
type RequirementEvidence struct {
	Level      string         `json:"level"`
	Direction  string         `json:"direction"`
	StatusCode string         `json:"statusCode"`
	MediaType  string         `json:"mediaType"`
	Property   string         `json:"property"`
	Example    map[string]any `json:"example,omitzero"`
}

func (e RequirementEvidence) Message(operation string) string {
	if e.Level == "demonstrated" {
		return fmt.Sprintf("%s can now return %s (%s) without %q.", operation, e.StatusCode, e.MediaType, e.Property)
	}
	return fmt.Sprintf("%s removed %q from the required list for %s (%s).", operation, e.Property, e.StatusCode, e.MediaType)
}

var (
	statusCode = regexp.MustCompile(`^[1-5][0-9]{2}$`)
	jsonMedia  = regexp.MustCompile(`^application/(?:[A-Za-z0-9._+-]+\+)?json$`)
	sampleName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)
)

// ExplainRequirement follows the operation's logical pointer, including when
// the physical source is shared. It never changes the compatibility verdict.
func ExplainRequirement(before, after *core.Object, change types.Change) *RequirementEvidence {
	if change.Category != string(types.ChangeTypeRequiredRemoved) || change.Severity != types.SeverityBreaking {
		return nil
	}
	path := strings.Split(change.Path, "/")
	if len(path) != 10 || path[1] != "paths" || !slices.Contains(httpMethods[:], path[3]) ||
		path[4] != "responses" || !statusCode.MatchString(path[5]) || path[6] != "content" || path[8] != "schema" || path[9] != "required" {
		return nil
	}
	field, _ := change.OldValue.Or(nil).(string)
	media := core.DecodeJSONPointerSegment(path[7])
	if !sampleName.MatchString(field) || !jsonMedia.MatchString(media) {
		return nil
	}
	evidence := &RequirementEvidence{Level: "detected", Direction: "response", Property: field, StatusCode: path[5], MediaType: media}
	// A schema can change even when HTTP forbids a response body (RFC 9110
	// §§ 6.4.1 and 15.3.6). Report the edit without claiming a payload.
	if path[3] == "head" || strings.HasPrefix(evidence.StatusCode, "1") {
		return evidence
	}
	switch evidence.StatusCode {
	case "204", "205", "304":
		return evidence
	}
	schema := func(doc *core.Object) *core.Object {
		version, _ := doc.Get("openapi").(string)
		if !strings.HasPrefix(version, "3.1.") || doc.Has("jsonSchemaDialect") && !supportedDialect(doc.Get("jsonSchemaDialect")) {
			return nil
		}
		for _, part := range path[1:9] {
			doc = object(doc.Get(core.DecodeJSONPointerSegment(part)))
		}
		return doc
	}
	left, right := schema(before), schema(after)
	if !plainResponse(left) || !plainResponse(right) {
		return evidence
	}
	body := syntheticObject(left, right, field)
	if body != nil && demonstratesOmission(left, right, field, body) {
		evidence.Level = "demonstrated"
		evidence.Example = body
	}
	return evidence
}

// Keep proof generation offline and bounded. Reject unknown assertions and
// contextual keywords rather than silently dropping them. Only the flat JSON
// subset below has identical semantics in JSON Schema and OAS 3.1 responses.
func plainResponse(schema *core.Object) bool {
	if schema.Get("type") != "object" {
		return false
	}
	for _, k := range schema.Keys() {
		switch k {
		case "type", "required", "properties", "title", "description", "example", "examples":
		case "additionalProperties":
			if _, ok := schema.Get(k).(bool); !ok {
				return false
			}
		default:
			return false
		}
	}
	props := object(schema.Get("properties"))
	if props == nil || len(props.Keys()) > 32 {
		return false
	}
	required, _ := core.AsArray(schema.Get("required"))
	if len(required) > 12 {
		return false
	}
	for _, name := range props.Keys() {
		if !sampleName.MatchString(name) {
			return false
		}
		prop := object(props.Get(name))
		if prop == nil {
			return false
		}
		for _, k := range prop.Keys() {
			switch k {
			case "type", "description", "title", "example", "examples", "default", "minLength", "maxLength", "minimum", "maximum", "minItems", "maxItems":
			case "items":
				item := object(prop.Get(k))
				if item == nil || len(item.Keys()) != 1 || !item.Has("type") {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

// Use fixed values only. Keep the other old requirements present, even if
// several names were removed in the same change.
func syntheticObject(left, right *core.Object, field string) map[string]any {
	body := map[string]any{}
	for _, schema := range []*core.Object{left, right} {
		props := object(schema.Get("properties"))
		required, _ := core.AsArray(schema.Get("required"))
		for _, raw := range required {
			name, ok := raw.(string)
			if !ok || !sampleName.MatchString(name) {
				return nil
			}
			if name == field {
				continue
			}
			switch object(props.Get(name)).Get("type") {
			case "string":
				body[name] = "example"
			case "integer", "number":
				body[name] = 0
			case "boolean":
				body[name] = false
			case "array":
				body[name] = []any{}
			default:
				return nil
			}
		}
	}
	if len(body) > 12 {
		return nil
	}
	return body
}

func compileResponse(schema *core.Object) *validator.Schema {
	const resource = "urn:contractual:response"
	data, err := json.Marshal(schema)
	if err != nil || len(data) > 16384 {
		return nil
	}
	var document any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&document) != nil {
		return nil
	}
	compiler := validator.NewCompiler()
	compiler.DefaultDraft(validator.Draft2020)
	if compiler.AddResource(resource, document) != nil {
		return nil
	}
	result, err := compiler.Compile(resource)
	if err != nil {
		return nil
	}
	return result
}

func demonstratesOmission(left, right *core.Object, field string, body map[string]any) bool {
	proposed := compileResponse(right)
	if proposed == nil || proposed.Validate(body) != nil {
		return false
	}
	previous := compileResponse(left)
	if previous == nil {
		return false
	}
	failure, ok := previous.Validate(body).(*validator.ValidationError)
	if !ok {
		return false
	}
	for len(failure.Causes) == 1 {
		failure = failure.Causes[0]
	}
	missing, ok := failure.ErrorKind.(*kind.Required)
	return ok && len(failure.InstanceLocation) == 0 && slices.Equal(missing.Missing, []string{field})
}
