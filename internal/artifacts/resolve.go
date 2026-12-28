// SPDX-License-Identifier: Apache-2.0

package artifacts

import (
	"errors"
	"net/url"
	"strconv"

	"github.com/contractual-dev/contractual/packages/differs/core"
)

// ResolveDocument expands an in-memory selection for structural comparison.
// Resolve only the exact references traced by Select. Cycles, ambiguous
// sibling constraints and excessive expansions cannot establish compatibility.
func ResolveDocument(source Source) (any, error) {
	doc, _, err := ResolveWithSelection(source)
	return doc, err
}

// ResolveWithSelection retains the exact offline graph used for expansion so
// reviewers can trace a resolved pointer back to its original file.
func ResolveWithSelection(source Source) (any, Selection, error) {
	s := selectSource(source, nil)
	if s.out.Problem != "" {
		return nil, s.out, errors.New(s.out.Problem)
	}
	budget := 250000
	doc, err := s.expand(s.docs[source.Entrypoint], source.Entrypoint, "", 0, &budget)
	return doc, s.out, err
}

func (s *selector) expand(value any, file, pointer string, depth int, budget *int) (any, error) {
	*budget--
	if depth > 256 || *budget < 0 {
		return nil, errors.New("reference expansion limit")
	}
	switch node := value.(type) {
	case *core.Object:
		if raw, ok := node.Get("$ref").(string); ok {
			target := s.out.Resolved[file+"#"+pointer+"/$ref"]
			ref, err := url.Parse(raw)
			if err != nil || target == "" || len(node.Keys()) != 1 {
				return nil, errors.New("unsupported reference or sibling")
			}
			child, ok := lookupPointer(s.docs[target], ref.Fragment)
			if !ok {
				return nil, errors.New("unresolved reference")
			}
			return s.expand(child, target, ref.Fragment, depth+1, budget)
		}
		out := core.NewObject()
		for _, k := range node.Keys() {
			child, err := s.expand(node.Get(k), file, pointer+"/"+core.EscapeJSONPointer(k), depth+1, budget)
			if err != nil {
				return nil, err
			}
			out.Set(k, child)
		}
		return out, nil
	case []any:
		if len(node) > *budget {
			return nil, errors.New("array expansion limit")
		}
		out := make([]any, len(node))
		for i, item := range node {
			child, err := s.expand(item, file, pointer+"/"+strconv.Itoa(i), depth+1, budget)
			if err != nil {
				return nil, err
			}
			out[i] = child
		}
		return out, nil
	default:
		return value, nil
	}
}
