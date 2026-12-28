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
	"github.com/contractual-dev/contractual/internal/registry"
)

// Package comes from an authorized Git revision, never a working directory.
// Delivery holds the independent reviewed record and current permission facts.
type Package struct {
	Delivery publication.Delivery
	Payload  artifacts.Payload
}

// Files rebuilds an approved archive tree from immutable reviewed inputs.
func (p Package) Files() (map[string]string, error) { return p.files() }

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
	files, err := packageFiles(payload, sum, map[string]string{
		"repository": m.Producer, "path": ".contractual/contracts/" + m.Contract,
		"commit": d.Commit, "releaseId": d.ReleaseID,
	})
	if err != nil {
		return nil, err
	}
	check := registry.Inspect(registry.Package{
		Name: m.Package, Version: m.Version, Manifest: files["package.json"], Files: files,
	})
	if check.Status != "verified" || check.Digest != m.Digest {
		return nil, fmt.Errorf("invalid npm artifact: %s", check.Problem)
	}
	return files, nil
}

// Preview renders only workspace identity. Consumers cannot mistake the
// exported bytes for an artifact bound to an approved release.
func Preview(payload artifacts.Payload) (map[string]string, error) {
	sum, err := artifacts.ReviewedDigest(payload)
	if err != nil {
		return nil, err
	}
	return packageFiles(payload, sum, map[string]string{"kind": "workspace"})
}

func packageFiles(payload artifacts.Payload, sum string, source map[string]string) (map[string]string, error) {
	var meta map[string]json.RawMessage
	if json.Unmarshal([]byte(payload.Metadata), &meta) != nil || meta == nil {
		return nil, errors.New("invalid npm metadata")
	}
	files := make(map[string]string)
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
		inventory = append(inventory, map[string]any{
			"path": path, "role": f.Role, "size": len(f.Data), "sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(f.Data))),
		})
	}

	marker := map[string]any{"formatVersion": "0.1.0", "type": payload.Type, "contract": payload.Name, "entrypoint": payload.Entrypoint}
	var err error
	meta["contractual"], err = json.Marshal(marker)
	if err != nil {
		return nil, err
	}
	native, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	marker["version"], marker["files"], marker["integrity"] = payload.Version, inventory, sum
	marker["source"] = source
	manifest, err := json.Marshal(marker)
	if err != nil {
		return nil, err
	}
	guide, err := artifacts.GenerateREADME(manifest)
	if err != nil {
		return nil, err
	}
	files["package.json"], files["contractual.json"], files["README.md"] = string(native), string(manifest), string(guide)
	if source["kind"] == "workspace" {
		files["README.md"] = "Workspace preview. No approved release.\n\n" + files["README.md"]
	}
	return files, nil
}

func integrity(data []byte) string {
	sum := sha512.Sum512(data)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

func npmEnvironment(home string) []string {
	return []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home, "NODE_DISABLE_COMPILE_CACHE=1", "npm_config_cache=" + filepath.Join(home, "cache"),
		"npm_config_globalconfig=" + filepath.Join(home, "globalrc"), "npm_config_userconfig=" + filepath.Join(home, "userrc"),
	}
}

// pack runs only the native packer, offline, with a private home and an
// allowlisted environment. Its output is never trusted as the file inventory.
func pack(ctx context.Context, files map[string]string) ([]byte, error) {
	return packWith(ctx, files, npmEnvironment)
}

// PackLocal uses the local operator's npm tooling. The trusted GitHub
// writer uses its separate, allowlisted packer environment.
func PackLocal(ctx context.Context, files map[string]string) ([]byte, error) {
	return packWith(ctx, files, func(home string) []string {
		return append(LocalToolEnv(), npmEnvironment(home)...)
	})
}

// LocalToolEnv drops registry and workflow credentials and npm overrides.
// Local tooling may include operator-supplied Node instrumentation.
func LocalToolEnv() []string {
	var out []string
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "NPM_") || strings.HasPrefix(key, "GITHUB_") || strings.HasPrefix(key, "GH_") || strings.Contains(key, "TOKEN") || strings.Contains(key, "PASSWORD") || strings.Contains(key, "SECRET") || strings.Contains(key, "KEY") {
			continue
		}
		out = append(out, v)
	}
	return out
}
func packWith(ctx context.Context, files map[string]string, env func(string) []string) ([]byte, error) {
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
	cmd.Env = env(tmp)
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
		return nil, errors.New("npm archive mismatch against approval")
	}
	return tgz, nil
}
