// SPDX-License-Identifier: Apache-2.0

package action

import (
	"strings"
	"testing"
)

func TestOrdersMediaSources(t *testing.T) {
	root, _, commit := diffRepo(t)
	const spec = "orders.openapi.yaml"
	const external = "schemas/Order.yaml"
	const op = "/paths/~1orders/post/responses/201/content/application~1json"
	const doc = `openapi: 3.1.0
info: {title: Orders, version: 1.0.0}
paths:
  /orders:
    post:
      responses:
        '201':
          description: Order created
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Order'}
components:
  schemas:
    Order: {$ref: './schemas/Order.yaml#/Order'}
`
	put(t, root, "contractual.yaml", "contracts:\n  orders-api:\n    source: "+spec+"\n")
	put(t, root, ".contractual/contracts/orders-api/version.json", `{"version":"1.0.0"}`)
	put(t, root, spec, doc)
	put(t, root, external, "Order:\n  type: object\n  required: [items]\n  properties:\n    items: {type: array, items: {type: string}}\n")
	base := commit()
	repo := gitRepo(root)
	old := repo.workspaceAt(base)
	c, _ := old.contract("orders-api")
	for _, tc := range []struct {
		name, spec, pointer, file, physical string
		line                                int
	}{
		{"remove referenced keyword", doc, op + "/schema/required", external, "/Order/required", 3},
		{"remove content", strings.Split(doc, "          content:")[0], op, spec, op, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			put(t, root, spec, tc.spec)
			put(t, root, external, "Order:\n  type: object\n  properties:\n    items: {type: array, items: {type: string}}\n")
			head := commit()
			got, err := CompareContract(root, c.Name, base)
			if err != nil || got.Compatible == nil || *got.Compatible || got.SuggestedBump != "major" || len(got.Findings) != 1 || got.Findings[0].Pointer != tc.pointer || got.Findings[0].Location != tc.file+"#"+tc.physical {
				t.Errorf("wrong CLI provenance: %+v %v", got, err)
			}
			result, findings, ok := compareContract("pr", c, old, repo.workspaceAt(head))
			want := revisionLocation{base, tc.file, tc.line, tc.physical}
			if !ok || result.SuggestedBump != "major" || len(findings) != 1 || findings[0].Path != tc.pointer || findings[0].Operation != "POST /orders" || findings[0].Before == nil || *findings[0].Before != want || findings[0].After != nil {
				t.Fatalf("want only base location %+v, got %+v", want, findings)
			}
		})
	}
}

func TestOrdersMediaTerminalRef(t *testing.T) {
	root, _, commit := diffRepo(t)
	const spec = "orders.openapi.yaml"
	const pointer = "/paths/~1orders/post/responses/201/content/application~1json/schema"
	put(t, root, "contractual.yaml", "contracts:\n  orders-api:\n    source: "+spec+"\n")
	put(t, root, ".contractual/contracts/orders-api/version.json", `{"version":"1.0.0"}`)
	put(t, root, spec, `openapi: 3.1.0
info: {title: Orders, version: 1.0.0}
paths:
  /orders:
    post:
      responses:
        '201':
          description: Order created
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Order'}
components:
  schemas:
    Order: {$ref: './shared.yaml#/Order'}
`)
	put(t, root, "shared.yaml", "Order: false\n")
	base := commit()
	put(t, root, "shared.yaml", "Order: true\n")
	head := commit()
	got, err := CompareContract(root, "orders-api", base)
	if err != nil || got.SuggestedBump != "major" || len(got.Findings) != 1 || got.Findings[0].Pointer != pointer || got.Findings[0].Location != "shared.yaml#/Order" {
		t.Errorf("wrong external schema location: %+v %v", got, err)
	}
	repo := gitRepo(root)
	old := repo.workspaceAt(base)
	c, _ := old.contract("orders-api")
	_, findings, ok := compareContract("pr", c, old, repo.workspaceAt(head))
	before := revisionLocation{base, "shared.yaml", 1, "/Order"}
	after := revisionLocation{head, "shared.yaml", 1, "/Order"}
	if !ok || len(findings) != 1 || findings[0].Before == nil || *findings[0].Before != before || findings[0].After == nil || *findings[0].After != after {
		t.Fatalf("expected both sides to identify the shared schema, got %+v", findings)
	}
}
