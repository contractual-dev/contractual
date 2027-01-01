// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/differs/jsonschema"
	"github.com/contractual-dev/contractual/packages/differs/openapi"
	"github.com/contractual-dev/contractual/packages/types"
)

type Finding struct {
	Evidence       *openapi.RequirementEvidence `json:"evidence,omitempty"`
	Message        string                       `json:"message"`
	Method         string                       `json:"method,omitempty"`
	Path           string                       `json:"path"`
	Pointer        string                       `json:"pointer"`
	Change         string                       `json:"change"`
	Classification string                       `json:"classification"`
	Code           string                       `json:"code"`
}

type Comparison struct {
	Reason        string              `json:"reason,omitempty"`
	Compatible    *bool               `json:"compatible,omitempty"`
	SuggestedBump types.SuggestedBump `json:"suggestedBump,omitempty"`
	Findings      []Finding           `json:"findings"`
}

func resolve(p Package, c Classification) (any, error) {
	files := map[string]string{}
	for name, data := range p.Files {
		switch name {
		case "README.md", "contractual.json", "package.json":
		default:
			files[name] = data
		}
	}
	return artifacts.ResolveDocument(artifacts.Source{Type: c.Type, Entrypoint: c.Entrypoint, Files: files})
}

// Compare uses verified package data in the requested direction. A missing
// verdict is distinct from a compatible result with no changes.
func Compare(old, next Package) Comparison {
	a, b := Inspect(old), Inspect(next)
	for _, c := range []Classification{a, b} {
		if c.Status == "unsupported" {
			return Comparison{Reason: "unsupported-format"}
		}
		if c.Status != "verified" {
			return Comparison{Reason: c.Status}
		}
	}
	if a.Type != b.Type {
		return Comparison{Reason: "incompatible-type"}
	}
	if old.Name != next.Name || a.Contract != b.Contract {
		return Comparison{Reason: "incompatible-identity"}
	}
	left, errA := resolve(old, a)
	right, errB := resolve(next, b)
	if errA != nil || errB != nil {
		return Comparison{Reason: "unknown-analysis"}
	}
	return CompareDocuments(a.Type, left, right)
}

// CompareDocuments applies the same directional policy to two resolved
// documents regardless of whether they originated in Git or a registry.
func CompareDocuments(kind string, left, right any) Comparison {
	var result types.DiffResult
	var before, after *core.Object
	if kind == "openapi" {
		before, _ = core.AsObject(left)
		after, _ = core.AsObject(right)
		if before == nil || after == nil || !artifacts.SameRecursiveTargets(before, after) {
			return Comparison{Reason: "unknown-analysis"}
		}
		result = openapi.DiffOpenAPIObjects(before, after)
	} else if kind == "json-schema" && left != nil && right != nil {
		result = jsonschema.DiffJSONSchemaObjects(left, right)
	} else {
		return Comparison{Reason: "unknown-analysis"}
	}
	if result.Summary.Unknown > 0 {
		return Comparison{Reason: "unknown-analysis"}
	}
	compatible := result.Summary.Breaking == 0
	out := Comparison{Compatible: &compatible, SuggestedBump: result.SuggestedBump, Findings: []Finding{}}
	for _, change := range result.Changes {
		f := Finding{Message: change.Message, Code: change.Category, Classification: string(change.Severity), Change: "modified", Pointer: change.Path, Path: change.Path}
		if change.Severity == types.SeverityNonBreaking {
			f.Classification = "compatible"
		}
		doc := after
		if strings.HasSuffix(change.Category, "-added") {
			f.Change = "added"
		} else if strings.HasSuffix(change.Category, "-removed") {
			f.Change, doc = "removed", before
		}
		rows := operations(doc, f)
		if kind == "openapi" {
			if evidence := openapi.ExplainRequirement(before, after, change); evidence != nil {
				for i := range rows {
					rows[i].Evidence = evidence
					rows[i].Message = evidence.Message(rows[i].Method + " " + rows[i].Path)
				}
			}
		}
		out.Findings = append(out.Findings, rows...)
	}
	return out
}

func operations(doc *core.Object, f Finding) []Finding {
	parts := strings.Split(f.Pointer, "/")
	if doc == nil || len(parts) < 3 || parts[1] != "paths" {
		return []Finding{f}
	}
	f.Path = core.DecodeJSONPointerSegment(parts[2])
	methods := []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}
	if len(parts) > 3 {
		if slices.Contains(methods, parts[3]) {
			f.Method = strings.ToUpper(parts[3])
		}
		return []Finding{f}
	}
	paths, _ := core.AsObject(doc.Get("paths"))
	path, _ := core.AsObject(paths.Get(f.Path))
	var out []Finding
	for _, method := range methods {
		if path.Has(method) {
			f.Method = strings.ToUpper(method)
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return []Finding{f}
	}
	return out
}
