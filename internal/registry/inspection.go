// SPDX-License-Identifier: Apache-2.0

// Package registry verifies contract identities from immutable package inputs.
// A registry read authenticates distribution bytes, not a producer's Git history.
package registry

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/packages/differs/core"
	"github.com/contractual-dev/contractual/packages/openapi/bundle"
)

type Package struct {
	Name, Version, Manifest string
	ReadDenied              bool
	Files                   map[string]string
}

type Source struct {
	Repository string `json:"repository"`
	Path       string `json:"path"`
	Commit     string `json:"commit"`
	ReleaseID  string `json:"releaseId"`
}

type Classification struct {
	Status, Problem, Contract, Version, Type, Entrypoint, Digest string
	Source                                                       Source
}

type marker struct {
	FormatVersion string `json:"formatVersion"`
	Contract      string `json:"contract"`
	Type          string `json:"type"`
	Entrypoint    string `json:"entrypoint"`
}

type document struct {
	marker
	Version string `json:"version"`
	Files   []struct {
		Path   string `json:"path"`
		Role   string `json:"role"`
		Size   *int   `json:"size"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
	Source    Source `json:"source"`
	Integrity string `json:"integrity"`
}

var (
	scopedName = regexp.MustCompile(`^@[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*$`)
	commitID   = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	releaseID  = regexp.MustCompile(`^[0-9a-f]{7}-[a-z]+-[a-z]+-[a-z]+$`)
	repoName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// Reject duplicate keys before decoding security-relevant fields. Go's JSON
// decoder otherwise accepts multiple spellings of one field.
func distinct(dec *json.Decoder, depth int) bool {
	if depth > 64 {
		return false
	}
	t, err := dec.Token()
	if err != nil {
		return false
	}
	if t != json.Delim('{') && t != json.Delim('[') {
		return true
	}
	keys := map[string]bool{}
	for dec.More() {
		if t == json.Delim('{') {
			raw, err := dec.Token()
			key, ok := raw.(string)
			if err != nil || !ok || keys[strings.ToLower(key)] {
				return false
			}
			keys[strings.ToLower(key)] = true
		}
		if !distinct(dec, depth+1) {
			return false
		}
	}
	_, err = dec.Token()
	return err == nil
}

func decode(s string, target any) bool {
	if !utf8.ValidString(s) || !json.Valid([]byte(s)) || !distinct(json.NewDecoder(strings.NewReader(s)), 0) {
		return false
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	return dec.Decode(target) == nil
}

func failure(status, problem string) Classification {
	return Classification{Status: status, Problem: problem}
}

func readMarker(data string) (marker, map[string]json.RawMessage, bool) {
	var m marker
	var obj map[string]json.RawMessage
	if !decode(data, &obj) || obj == nil {
		return m, nil, false
	}
	if value, exists := obj["contractual"]; exists {
		if !decode(string(value), &m) || m.FormatVersion == "" {
			return marker{}, nil, false
		}
		delete(obj, "contractual")
	}
	return m, obj, true
}

func validOrigin(s Source, contract string) bool {
	if s.Path != ".contractual/contracts/"+contract || !commitID.MatchString(s.Commit) || strings.Trim(s.Commit, "0") == "" || !releaseID.MatchString(s.ReleaseID) {
		return false
	}
	prefix, _, _ := strings.Cut(s.ReleaseID, "-")
	return strings.HasPrefix(s.Commit, prefix) && (repoName.MatchString(s.Repository) || strings.HasPrefix(s.Repository, "/"))
}

// Inspect checks both the registry marker and the downloaded data. An ordinary
// native package does not become verified just because a marker is present.
func Inspect(p Package) Classification {
	candidate, registered, ok := readMarker(p.Manifest)
	if !ok {
		return failure("inconsistent", "invalid registry manifest")
	}
	if candidate.FormatVersion == "" {
		return failure("ordinary", "package has no contractual marker")
	}
	if p.ReadDenied || p.Files == nil {
		return failure("unverified", "package read denied or unavailable")
	}
	var m document
	record := p.Files["contractual.json"]
	mark, metadata, ok := readMarker(p.Files["package.json"])
	if !ok || !decode(record, &m) || candidate != mark || mark != m.marker {
		return failure("inconsistent", "inconsistent contract marker and manifest")
	}
	if m.FormatVersion != "0.1.0" {
		return failure("unsupported", "unsupported formatVersion")
	}
	var name, version string
	if !ValidateName(p.Name) || json.Unmarshal(registered["name"], &name) != nil || name != p.Name ||
		json.Unmarshal(registered["version"], &version) != nil || version != p.Version ||
		json.Unmarshal(metadata["name"], &name) != nil || name != p.Name ||
		json.Unmarshal(metadata["version"], &version) != nil || version != p.Version || version != m.Version || !validOrigin(m.Source, m.Contract) {
		return failure("inconsistent", "package identity or declared source mismatch")
	}
	for key := range metadata {
		switch key {
		case "name", "version", "description", "license", "homepage", "repository", "keywords", "author", "bugs":
		default:
			return failure("inconsistent", "unlisted package metadata or scripts")
		}
	}
	guide, err := artifacts.GenerateREADME([]byte(record))
	if err != nil || string(guide) != p.Files["README.md"] || len(m.Files)+3 != len(p.Files) {
		return failure("inconsistent", "unlisted or missing file or invalid README")
	}
	meta, _ := json.Marshal(metadata)
	payload := artifacts.Payload{Name: m.Contract, Type: m.Type, Version: m.Version, Entrypoint: m.Entrypoint, Metadata: string(meta), Files: map[string]artifacts.File{}}
	source := artifacts.Source{Type: m.Type, Entrypoint: m.Entrypoint, Files: map[string]string{}, Mappings: map[string]string{}}
	for _, file := range m.Files {
		data, present := p.Files[file.Path]
		_, duplicate := payload.Files[file.Path]
		if !present || duplicate || file.Path == "contractual.json" || file.Path == "README.md" || file.Path == "package.json" ||
			(file.Role == "entrypoint") != (file.Path == m.Entrypoint) {
			return failure("inconsistent", "invalid file inventory")
		}
		if file.Size == nil || len(data) != *file.Size || fmt.Sprintf("%x", sha256.Sum256([]byte(data))) != file.SHA256 {
			return failure("integrity-failure", "file size or SHA256 hash mismatch")
		}
		payload.Files[file.Path] = artifacts.File{Role: file.Role, Data: data}
		source.Files[file.Path] = data
		if file.Role == "documentation" {
			source.Mappings[file.Path] = file.Path
		}
	}
	digest, err := artifacts.ReviewedDigest(payload)
	if err != nil || digest != m.Integrity {
		return failure("integrity-failure", "reviewed payload digest mismatch")
	}
	if selected := artifacts.Select(source); selected.Problem != "" || !maps.Equal(selected.Files, source.Files) {
		return failure("inconsistent", "unresolved reference or invalid payload selection")
	}
	if m.Type == "openapi" {
		parsed, err := bundle.Parse([]byte(source.Files[m.Entrypoint]))
		root, _ := core.AsObject(parsed)
		ver, _ := root.Get("openapi").(string)
		if err != nil || (!strings.HasPrefix(ver, "3.0.") && !strings.HasPrefix(ver, "3.1.")) || !root.Has("info") {
			return failure("inconsistent", "unsupported OpenAPI entrypoint")
		}
	}
	if !repoName.MatchString(m.Source.Repository) {
		m.Source.Repository = "" // Local producer paths are private.
	}
	return Classification{Status: "verified", Contract: m.Contract, Version: m.Version, Type: m.Type,
		Entrypoint: m.Entrypoint, Digest: digest, Source: m.Source}
}
