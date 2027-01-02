// SPDX-License-Identifier: Apache-2.0

package npmconsumer

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/contractual-dev/contractual/internal/adapters/npm"
	"github.com/contractual-dev/contractual/internal/registry"
)

// LockVersion serializes cooperating writers on one host for one registry,
// package and version. It does not protect other hosts or mutable dist-tags.
// Callers must re-read the registry before submitting and after any upload.
func (c *Client) LockVersion(ctx context.Context, name, version string) (func(), error) {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(c.Endpoint()+"\x00"+name+"\x00"+version)))
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		unlock, err := tryVersionLock(key)
		if err != nil {
			return nil, fmt.Errorf("local publication lock: %w", err)
		}
		if unlock != nil {
			return unlock, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

type Observation struct {
	Absent, First bool
	Latest        string
	Package       registry.Package
	Archive       []byte
}

// Observe reads through the selected identity only. A missing tarball is
// never interpreted as permission to recreate an existing package.
func (c *Client) Observe(ctx context.Context, name, version string) (Observation, error) {
	var out Observation
	if !registry.ValidateName(name) || !registry.Exact(version) {
		return out, errors.New("invalid npm version or name")
	}
	body, err := c.get(ctx, c.Endpoint()+strings.Replace(name, "/", "%2f", 1), 8<<20)
	if errors.Is(err, errMissing) {
		// Some providers hide permission errors behind 404. An initial upload
		// requires a provider grant. The native test registry reports forbidden
		// explicitly. GitHub Packages uses the separate approval Action.
		if !net.ParseIP(c.base.Hostname()).IsLoopback() || c.token == "" {
			return out, errors.New("first publication requires independent authorization")
		}
		var account struct{ Username string }
		raw, authErr := c.get(ctx, c.Endpoint()+"-/whoami", 4096)
		if authErr != nil || json.Unmarshal(raw, &account) != nil || account.Username == "" {
			return out, ErrDenied
		}
		return Observation{Absent: true, First: true}, nil
	}
	if err != nil {
		return out, err
	}
	var meta struct {
		Name     string
		Versions map[string]json.RawMessage
		Tags     map[string]string `json:"dist-tags"`
	}
	if json.Unmarshal(body, &meta) != nil || meta.Name != name || len(meta.Versions) == 0 {
		return out, errors.New("incomplete npm registry metadata")
	}
	out.Latest = meta.Tags["latest"]
	record, ok := meta.Versions[version]
	if !ok {
		if out.Latest == "" || meta.Versions[out.Latest] == nil {
			return out, errors.New("cannot establish registry default channel")
		}
		out.Absent = true
		return out, nil
	}
	out.Package, out.Archive, err = c.fetchVersion(ctx, registry.Request{Name: name, Selector: version}, version, record)
	if err == nil && c.base.Hostname() != "npm.pkg.github.com" {
		// A registry may persist immutable bytes before its separate tag
		// update fails. Recheck on every retry, even for existing versions.
		err = verifyStableDefault(name, version, out.Latest, meta.Versions[out.Latest])
	}
	return out, err
}

func verifyStableDefault(name, target, latest string, record json.RawMessage) error {
	wanted, err := semver.StrictNewVersion(target)
	if err != nil {
		return errors.New("invalid delivery target")
	}
	// Explicit beta delivery is independent of stable promotion.
	if wanted.Prerelease() != "" {
		return nil
	}
	current, err := semver.StrictNewVersion(latest)
	var actual struct{ Name, Version string }
	if err != nil || current.Prerelease() != "" || current.Metadata() != "" ||
		current.LessThan(wanted) || json.Unmarshal(record, &actual) != nil ||
		actual.Name != name || actual.Version != latest {
		return errors.New("incomplete delivery: latest must identify this stable version or a newer stable version")
	}
	return nil
}

// Channel rejects first betas and never moves an observed default backwards.
func (o Observation) Channel(version string) (string, error) {
	next, err := semver.StrictNewVersion(version)
	if err != nil || next.Metadata() != "" {
		return "", errors.New("unsupported publication version")
	}
	current, _ := semver.StrictNewVersion(o.Latest)
	if pre := next.Prerelease(); pre != "" {
		if o.First || current == nil || current.Prerelease() != "" {
			return "", errors.New("first beta blocked without default install channel safety")
		}
		if !strings.HasPrefix(pre, "beta.") {
			return "", errors.New("unsupported prerelease channel")
		}
		return "beta", nil
	}
	if !o.First && current == nil {
		return "", errors.New("unknown default channel")
	}
	if current != nil && current.GreaterThan(next) {
		return "contractual-" + version, nil
	}
	return "latest", nil
}

// RequireChannel checks the reviewed route, not a workspace assertion. Only
// stable default promotion requires provider support. An immutable historical
// upload and a beta on an established channel never write latest.
func (c *Client) RequireChannel(ctx context.Context, name, tag string) error {
	if tag != "latest" {
		return nil
	}
	if !registry.ValidateName(name) || c.base.Hostname() == "npm.pkg.github.com" {
		return errors.New("unsupported default channel provider")
	}
	url := c.Endpoint() + "-/contractual/v1/latest/" + strings.Replace(name, "/", "%2f", 1)
	body, err := c.get(ctx, url, 4096)
	if err != nil || string(body) != "contractual-monotonic-latest/v1\n"+c.Endpoint()+"\n"+name+"\n" {
		return errors.New("unsafe latest promotion: registry lacks a verified monotonic default channel for this package")
	}
	return nil
}

// Submit calls native npm with an already verified archive. Rebuild a private,
// single-destination user config instead of letting project files or a changed
// scope mapping redirect an upload. npm handles the immutable version write.
func (c *Client) Submit(ctx context.Context, name, version, tag string, data []byte) error {
	scope, short, _ := strings.Cut(name, "/")
	current, err := Configured(scope)
	if err != nil || current.Endpoint() != c.Endpoint() || current.token != c.token {
		return errors.New("npm registry route changed before upload")
	}
	if !registry.ValidateName(name) || !registry.Exact(version) || c.token == "" || strings.ContainsAny(c.token, "\n\r$") {
		return errors.New("npm publication permission required")
	}
	if c.base.Hostname() == "npm.pkg.github.com" {
		return errors.New("use the verified GitHub Packages publication Action")
	}
	if err := c.RequireChannel(ctx, name, tag); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "contractual-upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	configPath := filepath.Join(dir, "user.npmrc")
	configData := "registry=" + c.Endpoint() + "\n" + scope + ":registry=" + c.Endpoint() + "\n//" + c.base.Host + c.base.Path + ":_authToken=" + c.token + "\n"
	if err := os.WriteFile(configPath, []byte(configData), 0600); err != nil {
		return errors.New("cannot prepare isolated npm configuration")
	}
	file := filepath.Join(dir, strings.TrimPrefix(scope, "@")+"-"+short+"-"+version+".tgz")
	if err := os.WriteFile(file, data, 0600); err != nil {
		return errors.New("cannot prepare npm upload")
	}
	cmd := exec.CommandContext(ctx, "npm", "publish", file, "--access=restricted", "--tag", tag, "--registry", c.Endpoint(), "--ignore-scripts", "--no-audit", "--no-fund", "--no-update-notifier", "--fetch-retries=0", "--no-provenance")
	cmd.Dir = dir
	cmd.Env = append(npm.LocalToolEnv(), "HOME="+dir, "TMPDIR="+dir, "NODE_DISABLE_COMPILE_CACHE=1", "npm_config_userconfig="+configPath, "npm_config_globalconfig="+filepath.Join(dir, "global.npmrc"))
	for _, key := range []string{"cache", "fetch_timeout", "noproxy"} {
		if value := config(key); value != "" {
			cmd.Env = append(cmd.Env, "npm_config_"+key+"="+value)
		}
	}
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("npm executable required")
	}
	return uploadFailure(output, name, version)
}

// Read only npm's error code line. A registry port, path, request ID or
// timestamp can contain the digits 409 even when no request reached npm.
// Never expose raw diagnostics, which can contain scoped credentials.
func uploadFailure(output []byte, name, version string) error {
	for line := range strings.SplitSeq(string(output), "\n") {
		f := strings.Fields(line)
		if len(f) != 4 || f[0] != "npm" || (f[1] != "error" && f[1] != "ERR!") || f[2] != "code" {
			continue
		}
		switch f[3] {
		case "E401", "E403", "ENEEDAUTH":
			return errors.New("npm publication permission denied")
		case "E409", "EPUBLISHCONFLICT":
			return errors.New("npm version conflict")
		case "ETIMEDOUT", "ESOCKETTIMEDOUT", "ERR_SOCKET_TIMEOUT", "FETCH_ERROR", "ECONNRESET":
			return fmt.Errorf("npm upload timed out or lost its connection, verify exact %s@%s before retrying", name, version)
		}
		break
	}
	return fmt.Errorf("npm upload timed out or failed, verify exact %s@%s before retrying", name, version)
}
