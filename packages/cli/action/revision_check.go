// SPDX-License-Identifier: Apache-2.0

package action

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/versioning"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"github.com/contractual-dev/contractual/packages/cli/config"
	"github.com/contractual-dev/contractual/packages/cli/prompts"
	"github.com/contractual-dev/contractual/packages/cli/utils"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/differs/jsonschema"
	"github.com/contractual-dev/contractual/packages/differs/openapi"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/packages/types"
)

type revisions struct {
	BaseSHA          string `json:"baseSha"`
	HeadSHA          string `json:"headSha"`
	ProposedMergeSHA string `json:"proposedMergeSha"`
}

type comparison struct {
	From           string                        `json:"from"`
	To             string                        `json:"to"`
	Results        types.Array[types.DiffResult] `json:"results"`
	DeclaredImpact map[string]declaredImpact     `json:"declaredImpact,omitempty"`
}

type diagnostic struct {
	Scope   string `json:"scope"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type revisionResult struct {
	checkResult
	ProtocolVersion int                            `json:"protocolVersion"`
	Revisions       revisions                      `json:"revisions"`
	LintStatus      string                         `json:"lintStatus"`
	PR              *comparison                    `json:"pr,omitempty"`
	Cumulative      *cumulativeComparison          `json:"cumulative,omitempty"`
	Errors          []diagnostic                   `json:"errors"`
	Repository      string                         `json:"repository,omitempty"`
	Findings        types.Array[revisionFinding]   `json:"findings"`
	Decisions       map[string]versioning.Decision `json:"decisions,omitempty"`
}

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Only an explicit protocol version opts into Git comparisons. Earlier Actions
// may already send event revisions while expecting the snapshot-based result.
func checkRequest(runtime commands.Runtime) (any, error) {
	if runtime.Input == nil || prompts.IsTerminal(runtime.Input) {
		return check(runtime)
	}
	const limit = 4096
	data, err := io.ReadAll(io.LimitReader(runtime.Input, limit+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("cannot read Action check request (max 4096 bytes)")
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return check(runtime)
	}
	var request struct {
		revisions
		ProtocolVersion types.Optional[int]  `json:"protocolVersion"`
		Repository      string               `json:"repository"`
		Strict          types.Optional[bool] `json:"strict"`
	}
	if data[0] != '{' || decodeRequest(bytes.NewReader(data), &request) != nil {
		return nil, errors.New("invalid Action check request")
	}
	if !request.ProtocolVersion.IsSet() {
		return check(runtime)
	}
	if request.ProtocolVersion.Or(0) != 1 {
		return nil, errors.New("unsupported Action check protocol version")
	}
	for _, id := range []string{request.BaseSHA, request.HeadSHA, request.ProposedMergeSHA} {
		if !fullSHA.MatchString(id) || id == strings.Repeat("0", 40) {
			return nil, errors.New("check requires full baseSha, headSha and proposedMergeSha commit IDs")
		}
	}

	report := revisionResult{ProtocolVersion: 1, Revisions: request.revisions, LintStatus: "not-run"}
	repo := gitRepo(runtime.Cwd)
	from, problem := repo.mergeBase(request.revisions)
	if problem != nil {
		report.Errors = append(report.Errors, *problem)
		return report, nil
	}
	if request.Repository != "" {
		report.Repository = request.Repository
		report.Errors = []diagnostic{}
		if issue := repo.reviewWorkspace(&report, from, request.Strict.Or(true)); issue != nil {
			report.Errors = append(report.Errors, *issue)
		}
		return report, nil
	}
	pr, problem := repo.comparePR(from, request.HeadSHA)
	if problem != nil {
		report.Errors = append(report.Errors, *problem)
	} else {
		report.PR = pr
	}
	// Do not substitute a snapshot or the base branch tip for an approval.
	report.Errors = append(report.Errors, diagnostic{
		Scope: "cumulative", Code: "approval-unavailable",
		Message: "This CLI cannot yet reconstruct the last approved release. Cumulative impact is unknown.",
	})
	return report, nil
}

type gitRepo string

// Read only local objects. Do not fetch, follow replacements, run configured
// tools or pass raw Git/parser errors to a public pull request report.
func (repo gitRepo) read(args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "--literal-pathspecs"}, args...)...)
	cmd.Dir = string(repo)
	cmd.Env = git.LocalEnv(cmd)
	return cmd.Output()
}

func (repo gitRepo) mergeBase(event revisions) (string, *diagnostic) {
	history := &diagnostic{"pr", "history-unavailable", "Fetch complete history (fetch-depth: 0) and the PR merge commit, then retry."}
	shallow, err := repo.read("rev-parse", "--is-shallow-repository")
	if err != nil || strings.TrimSpace(string(shallow)) != "false" {
		return "", history
	}
	parents, err := repo.read("rev-list", "--parents", "-n", "1", event.ProposedMergeSHA)
	if err != nil {
		return "", history
	}
	if strings.TrimSpace(string(parents)) != event.ProposedMergeSHA+" "+event.BaseSHA+" "+event.HeadSHA {
		return "", &diagnostic{"pr", "revision-mismatch", "The proposed merge parents do not match the event. Refresh the PR revisions and retry."}
	}
	output, err := repo.read("merge-base", "--all", event.BaseSHA, event.HeadSHA)
	from := strings.TrimSpace(string(output))
	if err != nil || !fullSHA.MatchString(from) {
		return "", history
	}
	return from, nil
}

func (repo gitRepo) comparePR(from, head string) (*comparison, *diagnostic) {
	contracts, ok := repo.contracts(from, head)
	if !ok {
		return nil, &diagnostic{"pr", "layout-unsupported", "Use one unchanged root contractual.yaml or contractual.yml with explicit OpenAPI or JSON Schema file paths and built-in differs."}
	}
	pr := &comparison{From: from, To: head}
	for _, contract := range contracts {
		oldDoc := repo.document(from, contract)
		newDoc := repo.document(head, contract)
		if oldDoc == nil || newDoc == nil {
			return nil, &diagnostic{"pr", "document-unavailable", "Check that both revisions contain readable, self-contained contract documents with resolvable local references."}
		}
		var result types.DiffResult
		if contract.Type == types.ContractTypeOpenAPI {
			result = openapi.DiffOpenAPIObjects(oldDoc, newDoc)
		} else {
			result = jsonschema.DiffJSONSchemaObjects(oldDoc, newDoc)
		}
		if result.Summary.Unknown > 0 {
			return nil, &diagnostic{"pr", "classification-unavailable", "The native differ could not classify every change. Review the schema changes manually."}
		}
		if len(result.Changes) > 0 {
			result.Contract = contract.Name
			pr.Results = append(pr.Results, result)
		}
	}
	return pr, nil
}

// Accept a single regular file at an exact path, never a symlink or submodule.
func (repo gitRepo) blob(rev string, names ...string) ([]byte, bool) {
	list, err := repo.read(append([]string{"ls-tree", "--full-tree", "-lz", rev, "--"}, names...)...)
	if err != nil || bytes.Count(list, []byte{0}) != 1 {
		return nil, false
	}
	header, _, ok := strings.Cut(string(list), "\t")
	fields := strings.Fields(header)
	if !ok || len(fields) != 4 || (fields[0] != "100644" && fields[0] != "100755") || fields[1] != "blob" || !fullSHA.MatchString(fields[2]) {
		return nil, false
	}
	size, err := strconv.Atoi(fields[3])
	if err != nil || size > 8<<20 {
		return nil, false
	}
	data, err := repo.read("cat-file", "blob", fields[2])
	return data, err == nil && len(data) == size
}

func (repo gitRepo) contracts(from, to string) ([]types.ContractDefinition, bool) {
	before, ok := repo.blob(from, "contractual.yaml", "contractual.yml")
	after, exists := repo.blob(to, "contractual.yaml", "contractual.yml")
	if !ok || !exists || !bytes.Equal(before, after) {
		return nil, false
	}
	raw, err := utils.ParseYAML(before)
	if err != nil || !config.IsValidConfig(raw) {
		return nil, false
	}
	var cfg types.ContractualConfig
	data, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(data, &cfg) != nil || len(cfg.Contracts) == 0 {
		return nil, false
	}
	seen := make(map[string]bool)
	for _, c := range cfg.Contracts {
		if seen[c.Name] || c.Breaking.IsSet() || (c.Type != types.ContractTypeOpenAPI && c.Type != types.ContractTypeJSONSchema) {
			return nil, false
		}
		if !fs.ValidPath(c.Path) || c.Path == "." || strings.ContainsAny(c.Path, "\\*?[]{}:") {
			return nil, false
		}
		seen[c.Name] = true
	}
	return cfg.Contracts, true
}

func (repo gitRepo) document(rev string, contract types.ContractDefinition) *core.Object {
	data, ok := repo.blob(rev, contract.Path)
	if !ok {
		return nil
	}
	return parseDocument(data, contract.Type)
}

func parseDocument(data []byte, kind types.ContractType) *core.Object {
	parse := core.ParseJSON
	if kind == types.ContractTypeOpenAPI {
		parse = bundle.Parse
	}
	value, err := parse(data)
	if err != nil {
		return nil
	}
	resolved := core.ResolveRefs(value)
	doc, ok := core.AsObject(resolved.Schema)
	if !ok || len(resolved.Warnings) > 0 {
		return nil
	}
	if kind == types.ContractTypeOpenAPI {
		version, _ := doc.Get("openapi").(string)
		if _, ok := core.AsObject(doc.Get("paths")); !ok || (!strings.HasPrefix(version, "3.0.") && !strings.HasPrefix(version, "3.1.")) {
			return nil
		}
	}
	return doc
}
