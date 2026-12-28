// SPDX-License-Identifier: Apache-2.0

package action

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/artifacts"
)

func TestInPlaceSourceIsTheReviewedAndDistributedDocument(t *testing.T) {
	root, _, commit := diffRepo(t)
	const api = "services/payments/openapi.yaml"
	const money = "services/payments/components/Money.yaml"
	const currency = "shared/Currency.yaml"
	const other = "shared/private.json"
	const oldCurrency = "type: string\r\n"
	put(t, root, "contractual.yaml", "contracts:\n  payments-api:\n    source: "+api+"\n")
	put(t, root, ".contractual/contracts/payments-api/version.json", `{"version":"2.4.0"}`)
	put(t, root, ".contractual/contracts/payments-api/package.json", `{"name":"@acme/payments","version":"2.4.0"}`)
	put(t, root, api, `openapi: 3.0.3
info: {title: Payments, version: 2.4.0}
paths:
  /payments:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema: {$ref: './components/Money.yaml'}
      responses:
        '200': {description: OK}
`)
	put(t, root, money, "type: object\nproperties:\n  currency: {$ref: '../../../shared/Currency.yaml'}\n")
	// Commit the CRLF bytes verbatim even when the developer enables core.autocrlf.
	put(t, root, ".gitattributes", currency+" -text\n")
	put(t, root, currency, oldCurrency)
	put(t, root, other, "unrelated")
	first := commit()
	put(t, root, currency, "type: integer\n")
	diff, err := CompareContract(root, "payments-api", first)
	if err != nil || diff.Compatible == nil || *diff.Compatible || diff.SuggestedBump != "major" {
		t.Fatalf("missed breaking edit in original: %+v %v", diff, err)
	}
	second := commit()
	repo := gitRepo(root)
	old, current := repo.workspaceAt(first), repo.workspaceAt(second)
	if old == nil || current == nil {
		t.Fatal("cannot read committed original")
	}
	c, _ := old.contract("payments-api")
	impact, _, ok := compareContract("pr", c, old, current)
	if !ok || impact.SuggestedBump != "major" {
		t.Fatalf("review missed transitive edit: %+v", impact)
	}
	put(t, root, api, "uncommitted")
	ctx, err := ReadContractContext(root, c.Name, first, "", currency)
	if err != nil || ctx.File.Content != oldCurrency || len(ctx.Files) != 3 || ctx.Contract.Source != api {
		t.Fatalf("incorrect historical context %+v %v", ctx, err)
	}
	if _, err := ReadContractContext(root, c.Name, first, "", other); err == nil {
		t.Fatal("supplied unrelated file to consumer")
	}
	files, err := (git.History{Dir: root}).ContractFiles(t.Context(), first, c.Name)
	if err != nil || files[currency] != oldCurrency || !strings.HasPrefix(files[api], "openapi: 3.") || files[other] != "" {
		t.Fatalf("unexpected approved closure: %+v %v", files, err)
	}
	p, err := artifacts.Project(artifacts.Source{Type: c.Type, Entrypoint: c.Entrypoint, Files: files}, c.Name, c.Version)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := artifacts.ReviewedDigest(p)
	if err != nil || digest != ctx.Digest {
		t.Fatalf("approved and reviewed digests differ: %s %s %v", digest, ctx.Digest, err)
	}
}

func TestBooleanSourceReviewsAfterRegistration(t *testing.T) {
	dir, _, commit := diffRepo(t)
	repo := gitRepo(dir)
	const file = "events/order.schema.json"
	const producer = "acme/demo"
	put(t, dir, file, "true")
	put(t, dir, "contractual.yaml", "contracts:\n  orders:\n    source: "+file+"\n")
	put(t, dir, ".contractual/contracts/orders/version.json", `{"version":"1.0.0"}`)
	put(t, dir, ".contractual/changesets/initial-orders.md", "---\norders: initial\n---\nRegister orders.\n")
	first, err := repo.planProposal(proposalRequest{1, producer, commit(), nil})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range first.Files {
		if f.Content != nil {
			put(t, dir, f.Path, *f.Content)
		} else if err := os.Remove(filepath.Join(dir, f.Path)); err != nil {
			t.Fatal(err)
		}
	}
	base := commit()
	put(t, dir, "README.md", "Unrelated change")
	if retry, err := repo.planProposal(proposalRequest{1, producer, commit(), nil}); err != nil || len(retry.Files) != 0 {
		t.Fatalf("unchanged boolean blocked the queue: %+v, %v", retry, err)
	}
	put(t, dir, file, `{"type":"string"}`)
	local, err := CompareContract(dir, "orders", base)
	if err != nil || local.Compatible == nil || *local.Compatible || local.SuggestedBump != "major" {
		t.Fatalf("local narrowing: %+v, %v", local, err)
	}
	head := commit()
	report := revisionResult{Repository: producer, Revisions: revisions{base, head, head}}
	if issue := repo.reviewWorkspace(&report, base, false); issue != nil {
		t.Fatal(issue)
	}
	if len(report.PR.Results) != 1 || report.PR.Results[0].SuggestedBump != "major" ||
		len(report.Cumulative.Results) != 1 || report.Cumulative.Results[0].SuggestedBump != "major" {
		t.Fatalf("missed narrowing: %+v", report)
	}
}
