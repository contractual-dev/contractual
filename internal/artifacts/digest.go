// SPDX-License-Identifier: Apache-2.0

// Package artifacts plans contract data offline, before packing or delivery.
package artifacts

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Masterminds/semver/v3"
)

type File struct{ Role, Data string }

// Payload contains approved logical identity and original bytes. The physical
// workspace and eventual approval identifiers are deliberately not hashed.
type Payload struct {
	Name, Version, Type, Entrypoint string
	Metadata, Workspace, Commit     string
	ReleaseID                       string
	Modified                        int
	Files                           map[string]File
}

func checksum(data string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
}

func compareNames(a, b string) int {
	return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
}

// Metadata has already been projected to published fields. The provisional
// encoding supports ASCII property names, strings, safe integers, bools,
// arrays and null. Reject ambiguous or unsupported values instead of hashing
// a lossy conversion. The full JSON number domain is outside this version.
func decodeValue(dec *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("metadata nesting exceeds limit")
	}
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := token.(type) {
	case json.Delim:
		switch v {
		case '{':
			obj := map[string]any{}
			for dec.More() {
				key, err := dec.Token()
				name, ok := key.(string)
				if err != nil || !ok || len(name) != utf8.RuneCountInString(name) {
					return nil, errors.New("expected ASCII metadata key")
				}
				if _, exists := obj[name]; exists {
					return nil, errors.New("duplicate metadata key")
				}
				obj[name], err = decodeValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
			}
			_, err = dec.Token()
			return obj, err
		case '[':
			items := []any{}
			for dec.More() {
				item, err := decodeValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				items = append(items, item)
			}
			_, err = dec.Token()
			return items, err
		}
	case json.Number:
		const limit int64 = 1 << 53
		i, err := v.Int64()
		if err != nil || i <= -limit || i >= limit {
			return nil, errors.New("expected safe integer in metadata")
		}
		return i, nil
	case string:
		if strings.ContainsAny(v, "\u2028\u2029\ufffd") {
			return nil, errors.New("unsupported metadata character")
		}
	}
	return token, nil
}

func schemaRole(role string) bool {
	return role == "entrypoint" || role == "reference"
}

// DecodeMetadata rejects duplicate keys before field projection so ambiguous
// private flags or repository destinations cannot be erased during decoding.
func DecodeMetadata(data string) (map[string]any, error) {
	if !json.Valid([]byte(data)) || !utf8.ValidString(data) {
		return nil, errors.New("invalid metadata")
	}
	dec := json.NewDecoder(strings.NewReader(data))
	dec.UseNumber()
	value, err := decodeValue(dec, 0)
	meta, ok := value.(map[string]any)
	if err != nil || !ok {
		return nil, errors.New("unsupported or ambiguous metadata")
	}
	return meta, nil
}

// ReviewedDigest matches the provisional acceptance/support/approval.ts
// encoding on its admitted domain. Entrypoint and per-file roles are separate
// inputs to the digest. Select enforces their relationship before approval.
func ReviewedDigest(p Payload) (string, error) {
	if !safeLabel.MatchString(p.Name) || !safePath(p.Entrypoint) || !schemaRole(p.Files[p.Entrypoint].Role) || (p.Type != "openapi" && p.Type != "json-schema") {
		return "", errors.New("missing or invalid contract identity")
	}
	if _, err := semver.StrictNewVersion(p.Version); err != nil {
		return "", err
	}
	if p.Metadata == "" {
		p.Metadata = "{}"
	}
	meta, err := DecodeMetadata(p.Metadata)
	if err != nil {
		return "", err
	}
	var files []map[string]any
	for _, name := range slices.SortedFunc(maps.Keys(p.Files), compareNames) {
		f := p.Files[name]
		if !safePath(name) || !validRole(name, f.Role) {
			return "", errors.New("invalid reviewed file path or role")
		}
		files = append(files, map[string]any{
			"path": name, "role": f.Role, "size": len(f.Data), "sha256": checksum(f.Data),
		})
	}
	record := map[string]any{
		"name": p.Name, "version": p.Version, "type": p.Type,
		"entrypoint": p.Entrypoint, "metadata": meta, "files": files,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(record); err != nil {
		return "", err
	}
	return checksum(strings.TrimSuffix(buf.String(), "\n")), nil
}

var safeLabel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// GenerateREADME uses only the fields required to open the package offline.
func GenerateREADME(data []byte) ([]byte, error) {
	var m struct{ Contract, Version, Entrypoint string }
	if json.Unmarshal(data, &m) != nil || !safeLabel.MatchString(m.Contract) || !safePath(m.Entrypoint) {
		return nil, errors.New("invalid README identity")
	}
	if _, err := semver.StrictNewVersion(m.Version); err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "# %s %s\n\nOpen `%s`. Keep all referenced files together.\n", m.Contract, m.Version, m.Entrypoint), nil
}
