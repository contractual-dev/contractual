// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/artifacts"
)

func TestCompareRecursiveOpenAPI(t *testing.T) {
	const schema = `{"openapi":"3.1.0","info":{"title":"Orders","version":"5.0.0"},"paths":{"/orders":{"post":{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Item","description":"authored","default":"simple"}}}},"responses":{"200":{"description":"OK"}}}}},"components":{"schemas":{"Item":{"type":"object","properties":{"id":{"type":"string"},"next":{"$ref":"#/components/schemas/Item"}}}}}}`
	resolve := func(raw string) any {
		t.Helper()
		doc, err := artifacts.ResolveDocument(artifacts.Source{Type: "openapi", Entrypoint: "orders.json", Files: map[string]string{"orders.json": raw}})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	old := resolve(schema)
	if result := CompareDocuments("openapi", old, resolve(schema)); result.Compatible == nil || !*result.Compatible || len(result.Findings) != 0 {
		t.Fatalf("unexpected changes: %+v", result)
	}
	next := resolve(strings.Replace(schema, `"type":"string"`, `"type":"integer"`, 1))
	if result := CompareDocuments("openapi", old, next); result.Compatible == nil || *result.Compatible || len(result.Findings) == 0 {
		t.Fatalf("missed target change: %+v", result)
	}
	altered := resolve(strings.Replace(schema, `"next":{"$ref":"#/components/schemas/Item"}`, `"next":{"type":"object"}`, 1))
	if result := CompareDocuments("openapi", old, altered); result.Reason != "unknown-analysis" || result.Compatible != nil {
		t.Fatalf("changed recursion must be unknown: %+v", result)
	}
}
