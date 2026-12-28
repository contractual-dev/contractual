// SPDX-License-Identifier: Apache-2.0

package action

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"testing/fstest"
	"unicode/utf8"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/workspace"
	"github.com/contractual-dev/contractual/packages/cli/commands"
	"go.yaml.in/yaml/v3"
)

type sourcePR struct {
	Number   int    `json:"number"`
	MergeSHA string `json:"mergeSha"`
	HeadSHA  string `json:"headSha"`
}

type proposalRequest struct {
	ProtocolVersion int        `json:"protocolVersion"`
	Repository      string     `json:"repository"`
	BaseSHA         string     `json:"baseSha"`
	Associations    []sourcePR `json:"associations"`
}

type plannedFile struct {
	Path    string  `json:"path"`
	Content *string `json:"content"`
}

type proposalResult struct {
	ProtocolVersion int                 `json:"protocolVersion"`
	Repository      string              `json:"repository"`
	BaseSHA         string              `json:"baseSha"`
	Files           []plannedFile       `json:"files"`
	Contracts       []map[string]string `json:"contracts"`
}

// Return a complete plan for one immutable commit. No supplied report, tags,
// unstaged files or previous proposal branch participate in the calculation.
func proposal(runtime commands.Runtime) (proposalResult, error) {
	var req proposalRequest
	if runtime.Input == nil {
		return proposalResult{}, errors.New("missing proposal request")
	}
	const maxProposalBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(runtime.Input, maxProposalBytes+1))
	if err != nil || len(data) > maxProposalBytes || decodeRequest(bytes.NewReader(data), &req) != nil ||
		req.ProtocolVersion != 1 || !fullSHA.MatchString(req.BaseSHA) || req.Repository == "" {
		return proposalResult{}, errors.New("invalid proposal request")
	}
	repo := gitRepo(runtime.Cwd)
	if !repo.atHead(req.BaseSHA) {
		return proposalResult{}, errors.New("stale proposal base")
	}
	result, err := repo.planProposal(req)
	if err != nil {
		return proposalResult{}, err
	}
	if !repo.atHead(req.BaseSHA) {
		return proposalResult{}, errors.New("base changed during proposal")
	}
	return result, nil
}

func (repo gitRepo) atHead(sha string) bool {
	head, err := repo.read("rev-parse", "--verify", "HEAD")
	return err == nil && strings.TrimSpace(string(head)) == sha
}

func (repo gitRepo) planProposal(req proposalRequest) (proposalResult, error) {
	base := req.BaseSHA
	w := repo.workspaceAt(base)
	if w == nil || !w.validTargets() {
		return proposalResult{}, errors.New("invalid proposal workspace or changeset target")
	}
	// On a first-parent push, check the newly landed delta separately from
	// the cumulative queue. An approval push with no pending requests is a
	// no-op when the workspace equals the approved revisions.
	from := base
	if len(w.intents) > 0 {
		line, err := repo.read("rev-list", "--parents", "-1", base)
		ids := strings.Fields(string(line))
		if err != nil || len(ids) == 0 || ids[0] != base {
			return proposalResult{}, errors.New("missing proposal history")
		}
		// A registration can itself be the root commit. ReleaseHistory
		// separately rejects shallow checkouts before any approval decision.
		if len(ids) > 1 {
			from = ids[1]
		}
	}
	report := revisionResult{Repository: req.Repository, Revisions: revisions{base, base, base}}
	if issue := repo.reviewWorkspace(&report, from, false); issue != nil {
		return proposalResult{}, errors.New(issue.Code)
	}
	links, err := repo.sourceLinks(req, w)
	if err != nil {
		return proposalResult{}, err
	}
	result := proposalResult{1, req.Repository, base, []plannedFile{}, []map[string]string{}}
	var members []map[string]any
	for _, c := range w.contracts {
		d := report.Decisions[c.Name]
		if d.Status == "unchanged" {
			continue
		}
		if d.Status != "initial" && (d.Status != "covered" || d.Next == "" || d.Next == c.Version) {
			return proposalResult{}, fmt.Errorf("cannot propose %s: %s", c.Name, d.Status)
		}
		member, err := result.addMember(w, c, d.Prior, d.Next, links)
		if err != nil {
			return proposalResult{}, err
		}
		members = append(members, member)
	}
	if len(members) == 0 {
		return result, nil
	}
	if _, issue := workspace.Inspect(w.files); issue != nil {
		return proposalResult{}, errors.New("managed fields disagree after versioning")
	}
	for _, file := range w.intents {
		if len(file.Bumps) == 0 {
			return proposalResult{}, errors.New("empty changeset")
		}
		result.Files = append(result.Files, plannedFile{Path: file.Path})
	}
	identity, err := json.Marshal(members)
	if err != nil {
		return proposalResult{}, err
	}
	record, err := json.MarshalIndent(map[string]any{
		"producer": req.Repository, "words": reviewWords(identity), "contracts": members,
	}, "", "  ")
	if err != nil {
		return proposalResult{}, err
	}
	content := string(record) + "\n"
	result.Files = append(result.Files, plannedFile{".contractual/release.json", &content})
	return result, nil
}

// The Action verifies PR numbers and merge facts against GitHub. Bind those
// facts to the first-parent commits that actually landed each pending file.
// A direct commit gets no invented PR. Squashes have no second parent.
func (repo gitRepo) sourceLinks(req proposalRequest, w *revisionWorkspace) (map[string]sourcePR, error) {
	byCommit := make(map[string]sourcePR)
	numbers := make(map[int]bool)
	for _, pr := range req.Associations {
		if pr.Number < 1 || numbers[pr.Number] || byCommit[pr.MergeSHA].Number != 0 ||
			!fullSHA.MatchString(pr.MergeSHA) || !fullSHA.MatchString(pr.HeadSHA) {
			return nil, errors.New("invalid source association")
		}
		numbers[pr.Number] = true
		byCommit[pr.MergeSHA] = pr
	}
	links := make(map[string]sourcePR)
	for _, f := range w.intents {
		log, err := repo.read("log", "--first-parent", "--diff-merges=first-parent", "--no-patch", "--no-renames",
			"--no-show-signature", "--no-notes", "-1", "--format=%H %P", req.BaseSHA, "--", f.Path)
		fields := strings.Fields(string(log))
		if err != nil || len(fields) < 1 || len(fields) > 3 || !fullSHA.MatchString(fields[0]) {
			return nil, errors.New("cannot establish changeset provenance")
		}
		if pr, ok := byCommit[fields[0]]; ok {
			if len(fields) == 3 && fields[2] != pr.HeadSHA {
				return nil, errors.New("source head does not match the landed merge")
			}
			links[f.Path] = pr
		}
	}
	return links, nil
}

func (r *proposalResult) addMember(w *revisionWorkspace, c workspace.Contract, prior, next string, links map[string]sourcePR) (map[string]any, error) {
	dir := path.Join(".contractual/contracts", c.Name)
	write := func(file, content string) {
		name := path.Join(dir, file)
		w.files[name] = &fstest.MapFile{Data: []byte(content)}
		r.Files = append(r.Files, plannedFile{name, &content})
	}
	// The initial version was already selected and committed during setup.
	// Rewriting it would add an unchanged file to the exact approval delta.
	if prior == "" {
		if c.Version != next {
			return nil, errors.New("initial version differs from registration")
		}
	} else {
		write("version.json", "{\n  \"version\": \""+next+"\"\n}\n")
		edits, err := workspace.PlanSync(w.files, c.Name)
		if err != nil {
			return nil, err
		}
		for _, edit := range edits {
			updated, err := versionEdit(w.files[edit.Path].Data, edit)
			if err != nil {
				return nil, err
			}
			write(path.Base(edit.Path), updated)
		}
		c.Version = next
	}
	p, err := w.payload(c)
	if err != nil {
		return nil, err
	}
	digest, err := artifacts.ReviewedDigest(p)
	if err != nil {
		return nil, err
	}
	notes := "## " + next + "\n\n"
	sources := []sourcePR{}
	seen := make(map[int]bool)
	var entries []map[string]string
	for _, f := range w.intents {
		bump, ok := f.Bumps[c.Name]
		if !ok {
			continue
		}
		body := strings.TrimSpace(f.Body)
		notes += "- " + body
		entry := map[string]string{"path": f.Path, "bump": string(bump), "summary": body}
		if pr, ok := links[f.Path]; ok {
			notes += fmt.Sprintf(" (#%d)", pr.Number)
			entry["mergeSha"] = pr.MergeSHA
			if !seen[pr.Number] {
				sources = append(sources, pr)
				seen[pr.Number] = true
			}
		}
		notes += "\n"
		entries = append(entries, entry)
	}
	const title = "# Changelog\n\n"
	if old := w.files[path.Join(dir, "CHANGELOG.md")]; old != nil {
		if !utf8.Valid(old.Data) {
			return nil, errors.New("invalid changelog encoding")
		}
		notes += "\n" + strings.TrimPrefix(string(old.Data), title)
	}
	write("CHANGELOG.md", title+notes)
	r.Contracts = append(r.Contracts, map[string]string{"name": c.Name, "prior": prior, "next": next})
	member := map[string]any{
		"name": c.Name, "version": next, "prior": prior, "type": c.Type, "entrypoint": c.Entrypoint,
		"files": fileInventory(p), "digest": digest, "metadata": json.RawMessage(p.Metadata),
		"sources": sources, "changesets": entries,
	}
	if c.PackageName != "" {
		member["npm"] = map[string]string{"name": c.PackageName}
	}
	return member, nil
}

// Preserve every byte outside the existing managed string. Reject aliases,
// escaped forms and block scalars instead of reformatting a whole schema.
func versionEdit(data []byte, edit workspace.FieldEdit) (string, error) {
	invalid := errors.New("cannot safely synchronize " + edit.Path)
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) != 1 || !utf8.Valid(data) {
		return "", invalid
	}
	node := doc.Content[0]
	for _, key := range strings.Split(edit.Field, ".") {
		if node.Kind != yaml.MappingNode {
			return "", invalid
		}
		var child *yaml.Node
		for i := 0; i < len(node.Content); i += 2 {
			if node.Content[i].Value == key {
				if child != nil {
					return "", invalid
				}
				child = node.Content[i+1]
			}
		}
		if child == nil {
			return "", invalid
		}
		node = child
	}
	if node.Kind != yaml.ScalarNode || node.Value != edit.From || !fullVersionString(data, node) {
		return "", invalid
	}
	lines := strings.Split(string(data), "\n")
	line := []rune(lines[node.Line-1])
	start := node.Column - 1
	if line[start] == '"' || line[start] == '\'' {
		start++
	}
	if !strings.HasPrefix(string(line[start:]), edit.From) {
		return "", invalid
	}
	lines[node.Line-1] = string(line[:start]) + edit.To + string(line[start+len([]rune(edit.From)):])
	return strings.Join(lines, "\n"), nil
}

func fullVersionString(data []byte, node *yaml.Node) bool {
	lines := strings.Split(string(data), "\n")
	return node.Line > 0 && node.Line <= len(lines) && node.Column > 0 && node.Column <= utf8.RuneCountInString(lines[node.Line-1])
}

// Review words are a stable label, never a future approval identity.
func reviewWords(identity []byte) string {
	hash := sha256.Sum256(identity)
	a := strings.Fields("brave calm clear cool eager fair gentle kind quiet swift warm wild")
	b := strings.Fields("amber blue copper gold green indigo ivory lilac red rose silver teal")
	c := strings.Fields("bay brook cloud dawn field lake ocean river sky sun tide valley")
	return a[int(hash[0])%len(a)] + "-" + b[int(hash[1])%len(b)] + "-" + c[int(hash[2])%len(c)]
}
