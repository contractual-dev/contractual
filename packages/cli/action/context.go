// SPDX-License-Identifier: Apache-2.0

package action

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
)

// ContractContext is evidence about one local Git snapshot. The caller must
// establish approval separately. The payload digest does not cover services.
type ContractContext struct {
	ReportVersion string               `json:"reportVersion"`
	Command       string               `json:"command"`
	Commit        string               `json:"commit"`
	Contract      workspace.Contract   `json:"contract"`
	Digest        string               `json:"digest"`
	Declared      workspace.Dependents `json:"declared"`
	Files         []map[string]any     `json:"files"`
	Operations    []Operation          `json:"operations"`
	IndirectPaths []string             `json:"indirectPaths,omitempty"`
	File          *ContextFile         `json:"file,omitempty"`
}

type Operation struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Pointer     string `json:"pointer"`
	OperationID string `json:"operationId,omitempty"`
}

type ContextFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// ReadContractContext reuses the proposal reader and its file allowlist.
// An empty commit resolves HEAD exactly once. Never accept a ref expression,
// a tree, a replacement object or a fallback to working directory bytes.
func ReadContractContext(dir, name, commit, expected, file string) (*ContractContext, error) {
	repo := gitRepo(dir)
	if commit != "" && !fullSHA.MatchString(commit) {
		return nil, errors.New("expected a full Git commit ID")
	}
	rev := commit
	if rev == "" {
		rev = "HEAD"
	}
	raw, err := repo.read("rev-parse", "--verify", rev+"^{commit}")
	sha := strings.TrimSpace(string(raw))
	if err != nil || !fullSHA.MatchString(sha) || commit != "" && commit != sha {
		return nil, errors.New("commit unavailable in local Git history")
	}
	w := repo.workspaceAt(sha)
	if w == nil {
		return nil, errors.New("cannot read the contract workspace at this commit: check tracked files, versions and changesets")
	}
	c, ok := w.contract(name)
	if !ok {
		return nil, errors.New("local contract not found at this commit")
	}
	payload, err := w.payload(c)
	if err != nil {
		return nil, errors.New("cannot select the contract payload: check the entrypoint, references and package file rules")
	}
	digest, err := artifacts.ReviewedDigest(payload)
	if err != nil {
		return nil, errors.New("cannot compute the contract digest")
	}
	if expected != "" && digest != expected {
		return nil, errors.New("contract digest mismatch")
	}
	result := &ContractContext{
		ReportVersion: "1", Command: "contract context", Commit: sha, Contract: c, Digest: digest,
		Declared: w.dependencies[c.Name], Files: fileInventory(payload), Operations: []Operation{},
	}
	if file != "" {
		selected, ok := payload.Files[file]
		if !ok || !utf8.ValidString(selected.Data) {
			return nil, errors.New("requested file is not a selected UTF-8 contract file")
		}
		result.File = &ContextFile{Path: file, Content: selected.Data}
	}
	if c.Type == "openapi" {
		if err := result.indexOperations(payload.Files[c.Entrypoint].Data); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// Index direct operations without dereferencing external Path Items. Keep
// their paths visible so an empty index cannot imply that no operation exists.
func (c *ContractContext) indexOperations(data string) error {
	parse := bundle.Parse
	if strings.HasSuffix(c.Contract.Entrypoint, ".json") {
		parse = core.ParseJSON
	}
	raw, err := parse([]byte(data))
	doc, ok := core.AsObject(raw)
	version, _ := doc.Get("openapi").(string)
	if err != nil || !ok || !(strings.HasPrefix(version, "3.0.") || strings.HasPrefix(version, "3.1.")) {
		return errors.New("expected an OpenAPI 3.0 or 3.1 document")
	}
	if !doc.Has("paths") && strings.HasPrefix(version, "3.1.") {
		return nil
	}
	paths, ok := core.AsObject(doc.Get("paths"))
	if !ok {
		return errors.New("invalid OpenAPI paths")
	}
	routes := paths.Keys()
	slices.Sort(routes)
	escape := strings.NewReplacer("~", "~0", "/", "~1")
	for _, route := range routes {
		if !strings.HasPrefix(route, "/") {
			continue
		}
		item, ok := core.AsObject(paths.Get(route))
		if !ok {
			return errors.New("invalid OpenAPI Path Item")
		}
		if item.Has("$ref") {
			c.IndirectPaths = append(c.IndirectPaths, route)
		}
		for _, verb := range []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"} {
			if !item.Has(verb) {
				continue
			}
			operation, ok := core.AsObject(item.Get(verb))
			if !ok {
				return errors.New("invalid OpenAPI operation")
			}
			id, _ := operation.Get("operationId").(string)
			c.Operations = append(c.Operations, Operation{
				Method: strings.ToUpper(verb), Path: route,
				Pointer: "/paths/" + escape.Replace(route) + "/" + verb, OperationID: id,
			})
		}
	}
	return nil
}
