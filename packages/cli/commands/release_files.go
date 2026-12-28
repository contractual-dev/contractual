// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/contractual-dev/contractual/internal/adapters/git"
	"github.com/contractual-dev/contractual/internal/adapters/npm"
	"github.com/contractual-dev/contractual/internal/adapters/npmconsumer"
	"github.com/contractual-dev/contractual/internal/artifacts"
	"github.com/contractual-dev/contractual/internal/publication"
	"github.com/contractual-dev/contractual/internal/registry"
	"github.com/contractual-dev/contractual/internal/releases"
	"github.com/contractual-dev/contractual/internal/workspace"
	"go.yaml.in/yaml/v3"
)

// Compare declared provenance separately. Registry inspection redacts local
// filesystem paths in the ordinary consumer report.
func verifyRegistry(item npm.Package, current npmconsumer.Observation, packed []byte) error {
	m := item.Delivery.Approved
	actual := registry.Inspect(current.Package)
	var doc struct{ Source registry.Source }
	if actual.Status != "verified" || json.Unmarshal([]byte(current.Package.Files["contractual.json"]), &doc) != nil {
		return fmt.Errorf("registry integrity conflict: %s", actual.Problem)
	}
	if doc.Source.Repository != m.Producer {
		return errors.New("producer mismatch, origin conflict")
	}
	if actual.Digest != m.Digest || actual.Contract != m.Contract || doc.Source.Commit != item.Delivery.Commit || doc.Source.ReleaseID != item.Delivery.ReleaseID {
		return errors.New("registry content or approval conflict")
	}
	if packed != nil && !bytes.Equal(packed, current.Archive) {
		return errors.New("archive byte mismatch after publication")
	}
	return nil
}

// A receipt is not a retry journal. Preserve only a verified, installable
// archive in an operator-selected handoff directory, when requested.
func saveHandoff(m publication.Member, data []byte) (string, error) {
	dir := os.Getenv("CONTRACTUAL_ARCHIVE_DIR")
	if dir == "" {
		return "", nil
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("archive directory must be absolute")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	out, err := os.CreateTemp(dir, strings.ReplaceAll(strings.TrimPrefix(m.Package, "@"), "/", "-")+"-"+m.Version+"-*.tgz")
	if err != nil {
		return "", err
	}
	_, err = out.Write(data)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}

func verifyHandoff(ctx context.Context, dir, target string) (releaseReport, error) {
	if target == "" {
		return nil, errors.New("missing archive path")
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() || info.Size() > npm.MaxArchiveBytes {
		return nil, errors.New("missing or unsafe archive")
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, npm.MaxArchiveBytes+1))
	if err != nil {
		return nil, err
	}
	sum := sha512.Sum512(data)
	files, err := npm.Decode(data, "sha512-"+base64.StdEncoding.EncodeToString(sum[:]))
	if err != nil {
		return nil, fmt.Errorf("archive integrity mismatch: %w", err)
	}
	var doc struct {
		Source   registry.Source
		Contract string
	}
	if json.Unmarshal([]byte(files["contractual.json"]), &doc) != nil {
		return nil, errors.New("archive missing manifest")
	}
	h, err := git.OpenHistory(ctx, dir)
	if err != nil {
		return nil, err
	}
	a, err := releases.Resolve(h.Approvals, doc.Source.ReleaseID)
	if err != nil {
		return nil, err
	}
	record, err := h.Record(ctx, a)
	if err != nil {
		return nil, err
	}
	group, err := approvedGroup(ctx, h, a, record)
	if err != nil {
		return nil, err
	}
	for _, item := range group {
		if item.Delivery.Approved.Contract != doc.Contract {
			continue
		}
		expected, err := item.Files()
		if err != nil || !maps.Equal(expected, files) {
			return nil, errors.New("archive content mismatch against approval")
		}
		return releaseReport{"accepted": true, "sha256": fmt.Sprintf("%x", sha256.Sum256(data)), "commit": a.Commit, "releaseId": groupID(a)}, nil
	}
	return nil, errors.New("archive identity mismatch against approval")
}

// Export previews uncommitted data without running any registry tools.
// The destination must be new, and all writes are confined to that tree.
func exportWorkspace(dir, name, dest string) (releaseReport, error) {
	if name == "" || name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "/\\:") || dest == "" {
		return nil, errors.New("package export requires a contract and --output")
	}
	if !filepath.IsAbs(dest) {
		dest = filepath.Join(dir, dest)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var cfg git.Policy
	for _, file := range []string{"contractual.yaml", "contractual.yml"} {
		raw, err := root.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || yaml.Unmarshal(raw, &cfg) != nil {
			return nil, errors.New("invalid project configuration")
		}
	}
	sub, err := root.OpenRoot(filepath.Join(".contractual", "contracts", name))
	if err != nil {
		return nil, errors.New("contract not found")
	}
	defer sub.Close()
	src := artifacts.Source{Files: map[string]string{}, Mappings: cfg.Contracts[name].Documentation}
	var entrypoints []string
	budget := int64(64 << 20)
	err = fs.WalkDir(sub.FS(), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		switch file {
		case "openapi.json", "openapi.yaml", "schema.json":
			entrypoints = append(entrypoints, file)
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > budget || len(src.Files) >= 4096 {
			return errors.New("unsafe preview file or size limit")
		}
		budget -= info.Size()
		data, err := sub.ReadFile(filepath.FromSlash(file))
		if err != nil {
			return err
		}
		src.Files[file] = string(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if entry := cfg.Contracts[name].Source; entry != "" {
		if len(entrypoints) > 0 {
			return nil, errors.New("source conflicts with a managed entrypoint")
		}
		original, err := workspace.ReadSource(root.FS(), entry)
		if err != nil {
			return nil, err
		}
		if err := original.Include(src.Files); err != nil {
			return nil, err
		}
		src.Entrypoint, src.Type = original.Entrypoint, original.Type
	} else {
		src.Entrypoint, src.Type, err = workspace.ResolveEntrypoint(entrypoints, "")
		if err != nil {
			return nil, err
		}
	}
	var version struct{ Version string }
	if json.Unmarshal([]byte(src.Files["version.json"]), &version) != nil {
		return nil, errors.New("invalid version.json")
	}
	payload, err := artifacts.Project(src, name, version.Version)
	if err != nil {
		return nil, err
	}
	files, err := npm.Preview(payload)
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(dest, 0700); err != nil {
		return nil, err
	}
	out, err := os.OpenRoot(dest)
	if err != nil {
		return nil, err
	}
	defer out.Close()
	for path, data := range files {
		local := filepath.FromSlash(path)
		if err := out.MkdirAll(filepath.Dir(local), 0700); err != nil {
			return nil, err
		}
		if err := out.WriteFile(local, []byte(data), 0600); err != nil {
			return nil, err
		}
	}
	return releaseReport{"name": name, "output": dest, "preview": true}, nil
}
