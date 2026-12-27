// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"bytes"
	"context"
	"crypto/sha1" // npm's legacy shasum field only, never used for verification.
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/contractual-dev/contractual/internal/publication"
	"github.com/contractual-dev/contractual/internal/registry"
)

const githubRegistry = "https://npm.pkg.github.com/"

var (
	githubRepository = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)
	archiveID        = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
	errRoute         = errors.New("unapproved GitHub Packages destination")
)

type githubPackages struct {
	client    http.Client
	token     string
	members   map[publication.Member]bool
	initial   string
	submitted sync.Map
	mu        sync.Mutex
	evidence  map[publication.Member]GitHubEvidence
}

// GitHubEvidence is diagnostic only. A zero status means no HTTP response.
// It intentionally excludes URLs, response bodies and authentication data.
type GitHubEvidence struct {
	MetadataStatus     int  `json:"metadataStatus"`
	RepositoryStatus   int  `json:"repositoryStatus"`
	UploadStatus       int  `json:"uploadStatus"`
	ArchiveStatus      int  `json:"archiveStatus"`
	IntegrityAvailable bool `json:"integrityAvailable"`
}

func GitHubDiagnostics(reg Registry, m publication.Member) GitHubEvidence {
	c, ok := reg.(*githubPackages)
	if !ok {
		return GitHubEvidence{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.evidence[m]
}

func (c *githubPackages) record(m publication.Member, update func(*GitHubEvidence)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.evidence[m]
	update(&e)
	c.evidence[m] = e
}

// NewGitHubPackages binds one trusted workflow identity to the complete reviewed
// set. The caller must establish packages:write. For a first publication only,
// initial is a separately confirmed, previously unused package@version. Never
// infer this grant from a 404, PR input, package metadata or the approval itself.
func NewGitHubPackages(repository, token string, approved []publication.Member, initial string) (Registry, error) {
	owner, name, _ := strings.Cut(repository, "/")
	if !githubRepository.MatchString(repository) || name == "." || name == ".." || token == "" || strings.ContainsAny(token, " \r\n\t") || len(approved) == 0 {
		return nil, errRoute
	}
	c := &githubPackages{client: http.Client{
		Timeout:       60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, token: token, members: make(map[publication.Member]bool), initial: initial, evidence: make(map[publication.Member]GitHubEvidence)}
	confirmed := initial == ""
	seen := map[string]bool{}
	for _, m := range approved {
		if m.Producer != repository || (m.Registry != githubRegistry && m.Registry+"/" != githubRegistry) || !registry.ValidateName(m.Package) ||
			!strings.HasPrefix(m.Package, "@"+strings.ToLower(owner)+"/") || !registry.Exact(m.Version) || strings.Contains(m.Version, "+") || seen[m.Package] {
			return nil, errRoute
		}
		seen[m.Package], c.members[m] = true, true
		if initial == m.Package+"@"+m.Version {
			confirmed = true
		}
	}
	if !confirmed {
		return nil, errRoute
	}
	return c, nil
}

func metadataURL(m publication.Member) string {
	return githubRegistry + strings.Replace(m.Package, "/", "%2f", 1)
}

func (c *githubPackages) do(ctx context.Context, method, address string, data []byte, limit int64, initial bool) (int, []byte) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(data))
	if err != nil {
		return 0, nil
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Cache-Control", "no-cache, no-store")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "contractual-github-packages")
	if method == http.MethodPut {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Npm-Command", "publish")
		if initial {
			req.Header.Set("If-None-Match", "*")
		}
	}
	res, err := c.client.Do(req)
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return 0, nil
	}
	return res.StatusCode, body
}

func (c *githubPackages) privateRepo(ctx context.Context, m publication.Member) bool {
	status, body := c.do(ctx, http.MethodGet, "https://api.github.com/repos/"+m.Producer, nil, 1<<20, false)
	c.record(m, func(e *GitHubEvidence) { e.RepositoryStatus = status })
	var repo struct {
		FullName string `json:"full_name"`
		Private  bool
	}
	return status == 200 && json.Unmarshal(body, &repo) == nil && repo.FullName == m.Producer && repo.Private
}

type npmVersion struct {
	Name, Version string
	Dist          struct{ Tarball, Integrity string }
}

// Only GitHub's exact scoped download route may receive the workflow token.
// Parse before comparing so %40 and %2F are handled without a second decode.
func allowedDownload(m publication.Member, v npmVersion) bool {
	u, err := url.Parse(v.Dist.Tarball)
	if err != nil || u.Scheme != "https" || u.Host != "npm.pkg.github.com" || u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(v.Dist.Tarball, "#") {
		return false
	}
	key, ok := strings.CutPrefix(u.Path, "/download/"+m.Package+"/"+m.Version+"/")
	return ok && archiveID.MatchString(key)
}

func (c *githubPackages) download(ctx context.Context, m publication.Member, manifest json.RawMessage) Download {
	r := Download{Registry: m.Registry, Package: m.Package, Version: m.Version}
	var v npmVersion
	if json.Unmarshal(manifest, &v) != nil || v.Name != m.Package || v.Version != m.Version {
		return r
	}
	if c.members[m] {
		c.record(m, func(e *GitHubEvidence) { e.IntegrityAvailable = v.Dist.Integrity != "" })
	}
	if !strings.HasPrefix(v.Dist.Integrity, "sha512-") || !allowedDownload(m, v) {
		return r
	}
	r.Integrity = v.Dist.Integrity
	r.Status, r.Archive = c.do(ctx, http.MethodGet, v.Dist.Tarball, nil, MaxArchiveBytes, false)
	if c.members[m] {
		c.record(m, func(e *GitHubEvidence) { e.ArchiveStatus = r.Status })
	}
	r.Complete, r.ReadAuthorized = r.Status == 200, r.Status == 200
	return r
}

// A new version may only extend a visible, verified contract from this same
// producer. An ordinary npm package with a similar name is never adopted.
func (c *githubPackages) existing(ctx context.Context, m publication.Member, versions map[string]json.RawMessage) bool {
	var available []string
	for v := range versions {
		available = append(available, v)
	}
	previous, err := registry.SelectVersion("*", available)
	if err != nil {
		return false
	}
	m.Version = previous
	r := c.download(ctx, m, versions[previous])
	if !r.Complete {
		return false
	}
	files, err := Decode(r.Archive, r.Integrity)
	if err != nil {
		return false
	}
	p := registry.Inspect(registry.Package{Name: m.Package, Version: previous, Manifest: string(versions[previous]), Files: files})
	return p.Status == "verified" && p.Source.Repository == m.Producer && p.Contract == m.Contract
}

func (c *githubPackages) read(ctx context.Context, m publication.Member) Download {
	r := Download{Registry: m.Registry, Package: m.Package, Version: m.Version}
	if !c.members[m] {
		return r
	}
	status, body := c.do(ctx, http.MethodGet, metadataURL(m), nil, 8<<20, false)
	c.record(m, func(e *GitHubEvidence) {
		e.MetadataStatus = status
		e.ArchiveStatus = 0
		e.IntegrityAvailable = false
	})
	r.Status = status
	first := c.initial == m.Package+"@"+m.Version
	switch status {
	case 404:
		// An authenticated read of the private producer prevents using an expired
		// token with a first-publish grant. The grant itself comes from the owner.
		r.ReadAuthorized = first && c.privateRepo(ctx, m)
		r.Complete = r.ReadAuthorized
	case 200:
		var doc struct {
			Name     string
			Versions map[string]json.RawMessage
			Tags     map[string]string `json:"dist-tags"`
		}
		if json.Unmarshal(body, &doc) != nil || doc.Name != m.Package || len(doc.Versions) == 0 {
			return r
		}
		if v, ok := doc.Versions[m.Version]; ok {
			return c.download(ctx, m, v)
		}
		if !first && doc.Tags["contractual-"+m.Version] == "" && c.existing(ctx, m, doc.Versions) {
			r.Status, r.Complete, r.ReadAuthorized = 404, true, true
		}
	}
	return r
}

func (c *githubPackages) Read(ctx context.Context, m publication.Member) Download {
	r := c.read(ctx, m)
	if _, ok := c.submitted.Load(m); !ok {
		return r
	}
	// Propagation may lag an accepted or disconnected PUT. Retry GETs only.
	for _, delay := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second} {
		if r.Status != 404 && r.Status != 0 && r.Status < 500 {
			break
		}
		select {
		case <-ctx.Done():
			return r
		case <-time.After(delay):
			r = c.read(ctx, m)
		}
	}
	return r
}

// Submit the verified npm pack output directly using npm's registry protocol.
// A private userconfig, local npmrc or lifecycle script cannot reroute this PUT.
// Using a version-specific tag avoids advancing or rolling back latest.
func (c *githubPackages) Create(ctx context.Context, m publication.Member, channel string, tgz []byte) error {
	if !c.members[m] || channel != "" || strings.Contains(m.Version, "-") {
		return errRoute
	}
	data, err := githubUpload(m, tgz)
	if err != nil {
		return err
	}
	if _, loaded := c.submitted.LoadOrStore(m, true); loaded {
		return errors.New("publication already attempted")
	}
	r := c.read(ctx, m)
	if r.Status != 404 || !r.ReadAuthorized || !r.Complete {
		return errors.New("GitHub Packages absence no longer confirmed")
	}
	status, _ := c.do(ctx, http.MethodPut, metadataURL(m), data, 1<<20, c.initial == m.Package+"@"+m.Version)
	c.record(m, func(e *GitHubEvidence) { e.UploadStatus = status })
	if status != 200 && status != 201 {
		return errors.New("GitHub Packages did not acknowledge publication")
	}
	return nil
}

func githubUpload(m publication.Member, tgz []byte) ([]byte, error) {
	files, err := Decode(tgz, integrity(tgz))
	if err != nil {
		return nil, err
	}
	p := registry.Inspect(registry.Package{Name: m.Package, Version: m.Version, Manifest: files["package.json"], Files: files})
	if p.Status != "verified" || p.Digest != m.Digest || p.Source.Repository != m.Producer || p.Contract != m.Contract {
		return nil, errRoute
	}
	var manifest map[string]any
	if json.Unmarshal([]byte(files["package.json"]), &manifest) != nil {
		return nil, errRoute
	}
	if repo, exists := manifest["repository"]; exists {
		address, _ := repo.(string)
		if obj, ok := repo.(map[string]any); ok {
			address, _ = obj["url"].(string)
		}
		if strings.TrimSuffix(strings.TrimPrefix(address, "git+"), ".git") != "https://github.com/"+m.Producer {
			return nil, errRoute
		}
	}
	file := m.Package + "-" + m.Version + ".tgz"
	manifest["_id"] = m.Package + "@" + m.Version
	manifest["dist"] = map[string]any{
		"tarball":   githubRegistry + m.Package + "/-/" + file,
		"integrity": integrity(tgz), "shasum": fmt.Sprintf("%x", sha1.Sum(tgz)),
	}
	return json.Marshal(map[string]any{
		"_id": m.Package, "name": m.Package, "access": "restricted",
		"dist-tags":    map[string]string{"contractual-" + m.Version: m.Version},
		"versions":     map[string]any{m.Version: manifest},
		"_attachments": map[string]any{file: map[string]any{"content_type": "application/octet-stream", "data": tgz, "length": len(tgz)}},
	})
}
