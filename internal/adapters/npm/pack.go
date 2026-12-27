// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/publication"
)

// Package comes from an authorized Git revision, never a working directory.
// Delivery holds the independent reviewed record and current permission facts.
type Package struct {
	Delivery publication.Delivery
	Payload  artifacts.Payload
}

func (p Package) files() (map[string]string, error) {
	d, payload := p.Delivery, p.Payload
	m := d.Approved
	if !d.Validate() || d.Private || payload.Name != m.Contract || payload.Version != m.Version ||
		payload.Files[payload.Entrypoint].Role != "entrypoint" {
		return nil, errors.New("unapproved or private package")
	}
	sum, err := artifacts.ReviewedDigest(payload)
	if err != nil || sum != m.Digest {
		return nil, errors.New("reviewed payload mismatch")
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal([]byte(payload.Metadata), &meta) != nil {
		return nil, errors.New("invalid npm metadata")
	}
	var name, version string
	if json.Unmarshal(meta["name"], &name) != nil || name != m.Package ||
		json.Unmarshal(meta["version"], &version) != nil || version != m.Version {
		return nil, errors.New("npm identity mismatch")
	}
	for key := range meta {
		switch key {
		case "name", "version", "description", "license", "homepage", "repository", "keywords", "author", "bugs":
		default:
			return nil, errors.New("unexpected npm metadata")
		}
	}
	files := make(map[string]string)
	docs := make(map[string]string)
	seen := map[string]bool{"package.json": true, "contractual.json": true, "readme.md": true}
	var inventory []map[string]any
	for _, path := range slices.Sorted(maps.Keys(payload.Files)) {
		f := payload.Files[path]
		key := strings.ToLower(path)
		if seen[key] || f.Role == "entrypoint" && path != payload.Entrypoint {
			return nil, errors.New("conflicting package file")
		}
		seen[key] = true
		files[path] = f.Data
		if f.Role == "documentation" {
			docs[path] = path
		}
		inventory = append(inventory, map[string]any{
			"path": path, "role": f.Role, "size": len(f.Data), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(f.Data))),
		})
	}
	selected := artifacts.Select(artifacts.Source{Type: payload.Type, Entrypoint: payload.Entrypoint, Files: files, Mappings: docs})
	if selected.Problem != "" || !maps.Equal(selected.Files, files) {
		return nil, errors.New("incomplete or unexpected contract files")
	}

	marker := map[string]any{"formatVersion": "0.1.0", "type": payload.Type, "contract": payload.Name, "entrypoint": payload.Entrypoint}
	meta["contractual"], err = json.Marshal(marker)
	if err != nil {
		return nil, err
	}
	native, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	marker["version"], marker["files"], marker["integrity"] = m.Version, inventory, sum
	marker["source"] = map[string]string{
		"repository": m.Producer, "path": ".contractual/contracts/" + m.Contract,
		"commit": d.Commit, "releaseId": d.ReleaseID,
	}
	manifest, err := json.Marshal(marker)
	if err != nil {
		return nil, err
	}
	guide, err := artifacts.GenerateREADME(manifest)
	if err != nil {
		return nil, err
	}
	files["package.json"], files["contractual.json"], files["README.md"] = string(native), string(manifest), string(guide)
	return files, nil
}

func integrity(data []byte) string {
	sum := sha512.Sum512(data)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

func npmEnvironment(home string) []string {
	return []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "npm_config_cache=" + filepath.Join(home, "cache"),
		"npm_config_globalconfig=" + filepath.Join(home, "globalrc"), "npm_config_userconfig=" + filepath.Join(home, "userrc"),
	}
}

// pack runs only the native packer, offline, with a private home and an
// allowlisted environment. Its output is never trusted as the file inventory.
func pack(ctx context.Context, files map[string]string) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "contractual-npm-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	root, err := os.OpenRoot(tmp)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for name, data := range files {
		dst := filepath.Join("stage", filepath.FromSlash(name))
		if err := root.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return nil, err
		}
		if err := root.WriteFile(dst, []byte(data), 0600); err != nil {
			return nil, err
		}
	}
	if err := root.Mkdir("out", 0700); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "npm", "pack", "--offline", "--ignore-scripts",
		"--no-audit", "--no-fund", "--no-update-notifier", "--pack-destination", filepath.Join(tmp, "out"))
	cmd.Dir = filepath.Join(tmp, "stage")
	cmd.Env = npmEnvironment(tmp)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("npm pack failed: %w", err)
	}
	entries, err := os.ReadDir(filepath.Join(tmp, "out"))
	if err != nil || len(entries) != 1 || !entries[0].Type().IsRegular() {
		return nil, errors.New("expected one npm archive")
	}
	f, err := root.Open(filepath.Join("out", entries[0].Name()))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tgz, err := io.ReadAll(io.LimitReader(f, MaxArchiveBytes+1))
	if err != nil {
		return nil, err
	}
	actual, err := Decode(tgz, integrity(tgz))
	if err != nil || !maps.Equal(actual, files) {
		return nil, errors.New("npm archive differs from approval")
	}
	return tgz, nil
}
