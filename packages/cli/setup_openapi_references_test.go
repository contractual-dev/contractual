// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"strings"
	"testing"
)

func TestRegisterAnnotatedRecursiveOpenAPIWithoutEditingSource(t *testing.T) {
	dir := setupFixture(t)
	const file = "service/openapi.yaml"
	const spec = `openapi: 3.1.0
info: {title: Tree, version: 5.0.0}
paths:
  /nodes:
    get:
      parameters:
        - name: mode
          in: query
          schema:
            $ref: '#/components/schemas/Mode'
            description: The view to return
            default: short
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Node'}
components:
  schemas:
    Mode: {type: string, enum: [short, full]}
    Node:
      type: object
      properties:
        mode: {$ref: '#/components/schemas/Mode', description: Display mode}
        children:
          type: array
          items: {$ref: '#/components/schemas/Node'}
`
	fixtureFile(t, dir, file, spec)
	setupRun(t, dir, "", 0, "project", "init", "--path", file, "--name", "tree", "--initial-version", "5.0.0", "--yes")
	if setupRead(t, dir, file) != spec {
		t.Fatal("changed the schema")
	}
	if got := setupRead(t, dir, ".contractual/changesets/initial-tree.md"); !strings.Contains(got, "tree: initial") || !strings.Contains(got, "5.0.0") {
		t.Fatal(got)
	}
	if got := setupRead(t, dir, "contractual.yaml"); !strings.Contains(got, "source: "+file) {
		t.Fatal(got)
	}
}
