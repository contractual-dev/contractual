// SPDX-License-Identifier: Apache-2.0

package versioning

import (
	"encoding/json"
	"io/fs"
	"maps"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/bmatcuk/doublestar/v4"
	"github.com/contractual-dev/contractual/packages/changesets"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/differs/jsonschema"
	"github.com/contractual-dev/contractual/packages/differs/openapi"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
	"github.com/contractual-dev/contractual/packages/types"
)

// Contract holds the material supplied by a workspace reader. Document is
// self-contained. Supporting files use their paths in the planned package.
type Contract struct {
	Version, Document, Manifest string
	Files                       map[string]string
}

// Review describes an in-memory preview. For a local preview the proposed
// queue is also the current queue. A PR reader must supply Current separately.
type Review struct {
	Approved, Base, Head, Proposed map[string]Contract
	Previous, Current, Pending     []types.ChangesetFile
	Channel                        string
	FailOnBreaking, FullHistory    bool
}

// Plan keeps every contract's approval independent, including when a
// directory disappears and a different name is introduced in the same PR.
func Plan(r Review) map[string]Decision {
	decisions := make(map[string]Decision)
	for name, approved := range r.Approved {
		if _, exists := r.Proposed[name]; !exists {
			status := "removed"
			if !r.FullHistory {
				status = "unavailable"
			}
			decisions[name] = Decision{Prior: approved.Version, Status: status}
		}
	}
	for name, proposed := range r.Proposed {
		approved, exists := r.Approved[name]
		decisions[name] = Decision{Prior: approved.Version, Status: "unavailable"}
		if !r.FullHistory {
			continue
		}
		if _, err := semver.StrictNewVersion(proposed.Version); err != nil {
			continue
		}
		meta, valid := metadata(proposed.Manifest)
		if !valid {
			continue
		}
		if !exists {
			decisions[name] = Decision{Next: proposed.Version, Package: meta.Name, Status: "new"}
			continue
		}
		current := r.Current
		if current == nil {
			current = r.Pending
		}
		d := Decide(Facts{
			Name:           name,
			Prior:          approved.Version,
			Channel:        r.Channel,
			PR:             compareContracts(r.Base[name], r.Head[name]),
			Cumulative:     compareContracts(approved, proposed),
			Previous:       r.Previous,
			Current:        current,
			Pending:        r.Pending,
			FailOnBreaking: r.FailOnBreaking,
		})
		d.Package = meta.Name
		decisions[name] = d
	}
	return decisions
}

func document(source string) *core.Object {
	raw, err := bundle.Parse([]byte(source))
	if err != nil {
		return nil
	}
	resolved := core.ResolveRefs(raw)
	doc, ok := core.AsObject(resolved.Schema)
	if !ok || len(resolved.Warnings) != 0 {
		return nil
	}
	return doc
}

func compareContracts(from, to Contract) types.DiffResult {
	oldDoc, newDoc := document(from.Document), document(to.Document)
	if oldDoc == nil || newDoc == nil || oldDoc.Has("openapi") != newDoc.Has("openapi") {
		return types.DiffResult{}
	}
	var diff types.DiffResult
	if oldDoc.Has("openapi") {
		diff = openapi.DiffOpenAPIObjects(oldDoc, newDoc)
	} else {
		diff = jsonschema.DiffJSONSchemaObjects(oldDoc, newDoc)
	}
	changed, valid := packagingChanged(from, to)
	if !valid {
		return types.DiffResult{}
	}
	if changed && diff.SuggestedBump == types.SuggestedBumpNone {
		diff.SuggestedBump = types.SuggestedBumpPatch
	}
	return diff
}

// The version field is managed, not a reason to bump again. Only compare
// data intended for distribution. File selection and digest validation at
// application time are separate from this in-memory policy.
type manifest struct {
	Name, Description, License, Homepage string
	Files                                []string
}

func metadata(raw string) (manifest, bool) {
	var m manifest
	if raw == "" {
		return m, true
	}
	if json.Unmarshal([]byte(raw), &m) != nil || m.Name == "" {
		return manifest{}, false
	}
	return m, true
}

func distributed(files map[string]string, patterns []string) (map[string]string, bool) {
	selected := make(map[string]string)
	for name, value := range files {
		if !fs.ValidPath(name) {
			return nil, false
		}
		lower := strings.ToLower(name)
		if lower == "license" || lower == "license.md" || lower == "license.txt" {
			selected[name] = value
			continue
		}
		if !strings.HasSuffix(lower, ".md") || lower == "changelog.md" {
			continue
		}
		if patterns == nil {
			selected[name] = value
		}
		for _, pattern := range patterns {
			pattern = strings.TrimPrefix(pattern, "./")
			match, err := doublestar.Match(pattern, name)
			if err != nil {
				return nil, false
			}
			if match || strings.HasPrefix(name, strings.TrimSuffix(pattern, "/")+"/") {
				selected[name] = value
			}
		}
	}
	return selected, true
}

func packagingChanged(from, to Contract) (bool, bool) {
	before, oldOK := metadata(from.Manifest)
	after, newOK := metadata(to.Manifest)
	if !oldOK || !newOK {
		return false, false
	}
	oldFiles, oldOK := distributed(from.Files, before.Files)
	newFiles, newOK := distributed(to.Files, after.Files)
	metadataChanged := before.Name != "" && after.Name != "" &&
		(before.Name != after.Name || before.Description != after.Description || before.License != after.License || before.Homepage != after.Homepage)
	return metadataChanged || !maps.Equal(oldFiles, newFiles), oldOK && newOK
}

// CheckFirstPublication identifies an existing version eligible for review.
// This check supplies no publication authorization or registry evidence.
func CheckFirstPublication(name string, approved, proposed Contract, pending []types.ChangesetFile) string {
	if _, ok := changesets.AggregateBumps(pending)[name]; ok {
		return "pending-intent"
	}
	changed, valid := packagingChanged(approved, proposed)
	if _, err := semver.StrictNewVersion(approved.Version); err != nil || !valid || changed ||
		approved.Version != proposed.Version || approved.Document == "" || approved.Document != proposed.Document ||
		!maps.Equal(approved.Files, proposed.Files) {
		return "payload-mismatch"
	}
	return "review-current-version"
}
