// SPDX-License-Identifier: Apache-2.0

// Package npmconsumer reads scoped packages without installing dependencies,
// executing npm or trusting configuration from a producer checkout.
package npmconsumer

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/internal/adapters/npm"
	"github.com/contractual-dev/contractual/internal/registry"
)

var (
	ErrDenied  = errors.New("npm read permission denied")
	errMissing = errors.New("npm read failed (HTTP 404)")
)

type Client struct {
	base   *url.URL
	token  string
	search bool
}

func config(key string) string {
	if value := os.Getenv("npm_config_" + key); value != "" {
		return value
	}
	return os.Getenv("NPM_CONFIG_" + strings.ToUpper(key))
}

// Configured uses an explicit npm registry and an authority/path-bound token
// from the user's npmrc. Unsupported configurations fail without falling back
// to the public registry or another identity.
func Configured(scope string) (*Client, error) {
	values := map[string]string{}
	file := config("userconfig")
	if file == "" {
		if home, err := os.UserHomeDir(); err == nil {
			file = filepath.Join(home, ".npmrc")
		}
	}
	if file != "" {
		if !filepath.IsAbs(file) {
			return nil, errors.New("npm userconfig must be an absolute path")
		}
		f, err := os.Open(file)
		if err != nil && (!errors.Is(err, os.ErrNotExist) || config("userconfig") != "") {
			return nil, errors.New("cannot read npm user configuration")
		}
		if err == nil {
			defer f.Close()
			s := bufio.NewScanner(f)
			for s.Scan() {
				k, v, _ := strings.Cut(s.Text(), "=")
				values[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
			if s.Err() != nil {
				return nil, errors.New("invalid npm user configuration")
			}
		}
	}
	endpoint := values["registry"]
	if value := config("registry"); value != "" {
		endpoint = value
	}
	if value := values[scope+":registry"]; scope != "" && value != "" {
		endpoint = value
	}
	base, err := url.Parse(endpoint)
	if err != nil || !safeURL(base) {
		return nil, errors.New("configure an npm HTTPS registry or loopback test registry")
	}
	base.Path = strings.TrimSuffix(base.Path, "/") + "/"
	token := values["//"+base.Host+base.Path+":_authToken"]
	if strings.HasPrefix(token, "${") && strings.HasSuffix(token, "}") {
		varName := token[2 : len(token)-1]
		if varName != "NODE_AUTH_TOKEN" && varName != "NPM_TOKEN" {
			return nil, errors.New("unsupported npm token variable")
		}
		token = os.Getenv(varName)
		if token == "" {
			return nil, errors.New("configured npm token is unavailable")
		}
	}
	// Scope-only configuration authorizes inspection of known packages,
	// not an inventory scan. Search needs an explicit default npmrc route.
	return &Client{base: base, token: token, search: scope == "" && values["registry"] == base.String() && base.Hostname() != "npm.pkg.github.com"}, nil
}

func safeURL(u *url.URL) bool {
	secure := u.Scheme == "https" || u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()
	if !secure || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(u.Path, "\\%") {
		return false
	}
	return u.Path == "" || path.Clean(u.Path) == strings.TrimSuffix(u.Path, "/") || u.Path == "/"
}

func (c *Client) Endpoint() string { return c.base.String() }

func (c *Client) get(ctx context.Context, address string, limit int64) ([]byte, error) {
	return c.getWithQuery(ctx, address, "", limit)
}

func (c *Client) getWithQuery(ctx context.Context, address, query string, limit int64) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || !safeURL(u) || u.Scheme != c.base.Scheme || u.Host != c.base.Host || !strings.HasPrefix(u.Path, c.base.Path) {
		return nil, errors.New("archive is outside the configured npm registry")
	}
	u.RawQuery = query
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, errors.New("invalid npm request")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Accept-Encoding", "identity")
	client := http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, errors.New("npm registry read failed")
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case 200:
	case 401, 403:
		return nil, ErrDenied
	case 404:
		return nil, errMissing
	default:
		return nil, fmt.Errorf("npm read failed (HTTP %d)", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, errors.New("incomplete npm response or size limit exceeded")
	}
	return body, nil
}

// Fetch pins both the registry metadata and the selected tarball. The lock
// URL is evidence only. Never forward credentials to an endpoint from it.
func (c *Client) Fetch(ctx context.Context, request registry.Request) (registry.Package, error) {
	var empty registry.Package
	if !registry.ValidateName(request.Name) {
		return empty, errors.New("expected a scoped npm package name")
	}
	body, err := c.get(ctx, c.Endpoint()+strings.Replace(request.Name, "/", "%2f", 1), 8<<20)
	if err != nil {
		return empty, err
	}
	var metadata struct {
		Name     string
		Versions map[string]json.RawMessage
	}
	if json.Unmarshal(body, &metadata) != nil || metadata.Name != request.Name {
		return empty, errors.New("registry package identity mismatch")
	}
	versions := make([]string, 0, len(metadata.Versions))
	for v := range metadata.Versions {
		versions = append(versions, v)
	}
	version, err := registry.SelectVersion(request.Selector, versions)
	if err != nil {
		return empty, err
	}
	manifest := metadata.Versions[version]
	pkg, _, err := c.fetchVersion(ctx, request, version, manifest)
	return pkg, err
}

func (c *Client) fetchVersion(ctx context.Context, request registry.Request, version string, manifest json.RawMessage) (registry.Package, []byte, error) {
	var empty registry.Package
	var err error
	var item struct {
		Name, Version string
		Dist          struct{ Tarball, Integrity string }
	}
	if json.Unmarshal(manifest, &item) != nil || item.Name != request.Name || item.Version != version || item.Dist.Tarball == "" || item.Dist.Integrity == "" {
		return empty, nil, errors.New("invalid npm version or archive integrity")
	}
	if request.Resolved != "" || request.Integrity != "" {
		if item.Dist.Tarball != request.Resolved || item.Dist.Integrity != request.Integrity {
			return empty, nil, errors.New("registry artifact differs from package-lock.json")
		}
	}
	var tgz []byte
	if c.base.Hostname() == "npm.pkg.github.com" {
		if c.Endpoint() != "https://npm.pkg.github.com/" {
			return empty, nil, errors.New("invalid GitHub Packages registry")
		}
		var status int
		status, tgz = npm.GitHubArchive(ctx, nil, c.token, request.Name, version, item.Dist.Tarball)
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return empty, nil, ErrDenied
		}
		if status != http.StatusOK {
			return empty, nil, fmt.Errorf("GitHub archive read failed (HTTP %d)", status)
		}
	} else {
		tgz, err = c.get(ctx, item.Dist.Tarball, npm.MaxArchiveBytes)
		if err != nil {
			return empty, nil, err
		}
	}
	files, err := npm.Decode(tgz, item.Dist.Integrity)
	if err != nil {
		return empty, nil, err
	}
	registered := string(manifest)
	if c.Endpoint() == "https://npm.pkg.github.com/" {
		registered = npm.GitHubManifest(manifest, files)
	}
	return registry.Package{Name: request.Name, Version: version, Manifest: registered, Files: files}, tgz, nil
}

// Candidates looks at a bounded, access-filtered page of npm search results.
// Search may silently filter inaccessible entries. This is never evidence of
// complete coverage. Confirm each candidate against its exact archive.
func (c *Client) Candidates(ctx context.Context) ([]registry.Package, bool, error) {
	if !c.search {
		return nil, false, nil
	}
	data, err := c.getWithQuery(ctx, c.Endpoint()+"-/v1/search", "text=%40&size=20", 2<<20)
	if errors.Is(err, errMissing) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	var page struct {
		Objects []struct {
			Package struct{ Name, Version string }
		}
	}
	if json.Unmarshal(data, &page) != nil || len(page.Objects) > 20 {
		return nil, true, errors.New("invalid npm search results")
	}
	if len(page.Objects) == 0 {
		return nil, true, errors.New("npm inventory returned no visible candidates, check registry access")
	}
	var results []registry.Package
	for _, hit := range page.Objects {
		name, version := hit.Package.Name, hit.Package.Version
		if !registry.ValidateName(name) || !registry.Exact(version) {
			continue
		}
		scope, _, _ := strings.Cut(name, "/")
		scoped, err := Configured(scope)
		if err != nil || scoped.Endpoint() != c.Endpoint() {
			continue
		}
		p, err := c.Fetch(ctx, registry.Request{Name: name, Selector: version})
		if err != nil {
			return nil, true, err
		}
		if registry.Inspect(p).Status == "verified" {
			results = append(results, p)
		}
	}
	return results, true, nil
}
