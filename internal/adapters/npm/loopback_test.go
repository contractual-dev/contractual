// SPDX-License-Identifier: Apache-2.0

package npm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/contractual-dev/contractual/internal/publication"
)

// Exercise the real npm client against a test-owned loopback socket. Only the
// PUT is npm's wire protocol. The test reader independently asks the fixture for
// exact bytes and integrity. It has no access to the publisher's local state.
type npmFixture struct {
	*httptest.Server
	mu      sync.Mutex
	fault   string
	blocked bool
	stored  map[string][]byte
	writes  []string
}

func fixture(t *testing.T, fault string) *npmFixture {
	t.Helper()
	f := &npmFixture{fault: fault, stored: make(map[string][]byte)}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	if !strings.HasPrefix(f.URL, "http://127.0.0.1:") {
		t.Fatal("loopback required")
	}
	return f
}

func (f *npmFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method == http.MethodGet {
		if f.blocked {
			w.WriteHeader(503)
			return
		}
		data, exists := f.stored[r.URL.Query().Get("exact")]
		if !exists {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("X-Test-Integrity", archiveIntegrity(data))
		w.Write(data)
		return
	}
	if r.Method != http.MethodPut || r.Header.Get("Authorization") != "Bearer loopback-fixture" {
		w.WriteHeader(403)
		return
	}
	var doc struct {
		Name        string
		Tags        map[string]string                `json:"dist-tags"`
		Attachments map[string]struct{ Data []byte } `json:"_attachments"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&doc) != nil || r.URL.Path != "/"+doc.Name ||
		len(doc.Attachments) != 1 || len(doc.Tags) != 1 || doc.Tags["fixture"] == "" {
		w.WriteHeader(400)
		return
	}
	id := doc.Name + "@" + doc.Tags["fixture"]
	f.writes = append(f.writes, id)
	if _, ok := f.stored[id]; ok {
		w.WriteHeader(409)
		return
	}
	lost := doc.Name == "@acme/orders-api" && f.fault != ""
	if !lost || f.fault == "after" {
		for _, a := range doc.Attachments {
			f.stored[id] = a.Data
		}
	}
	if lost {
		f.blocked = true
		f.fault = ""
		panic(http.ErrAbortHandler)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)
	io.WriteString(w, `{"ok":true}`)
}

type loopback struct {
	server *httptest.Server
	reads  []string
}

func (c *loopback) Read(ctx context.Context, m publication.Member) Download {
	c.reads = append(c.reads, key(m))
	v := Download{Registry: c.server.URL, Package: m.Package, Version: m.Version}
	req, err := http.NewRequestWithContext(ctx, "GET", c.server.URL+"/?exact="+key(m), nil)
	if err != nil {
		return v
	}
	resp, err := c.server.Client().Do(req)
	if err != nil {
		return v
	}
	defer resp.Body.Close()
	v.Status = resp.StatusCode
	v.Archive, err = io.ReadAll(io.LimitReader(resp.Body, MaxArchiveBytes+1))
	v.Integrity = resp.Header.Get("X-Test-Integrity")
	// This private socket always grants this test reader full visibility.
	v.ReadAuthorized = true
	v.Complete = err == nil
	return v
}

func (c *loopback) Create(ctx context.Context, m publication.Member, channel string, data []byte) error {
	endpoint := c.server.URL
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") || m.Registry != endpoint || !strings.HasPrefix(m.Package, "@acme/") || channel != "" {
		return errors.New("only the isolated fixture is allowed")
	}
	stage, err := os.MkdirTemp("", "loopback-npm-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, "artifact.tgz"), data, 0600); err != nil {
		return err
	}
	conf := "@acme:registry=" + endpoint + "/\n" + strings.TrimPrefix(endpoint, "http:") + "/:_authToken=loopback-fixture\n"
	if err := os.WriteFile(filepath.Join(stage, ".npmrc"), []byte(conf), 0600); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "npm", "publish", "./artifact.tgz",
		"--registry="+endpoint+"/", "--fetch-retries=0", "--tag=fixture", "--access=restricted",
		"--ignore-scripts", "--no-audit", "--no-fund", "--no-update-notifier", "--no-provenance")
	cmd.Dir = stage
	cmd.Env = npmEnvironment(stage)
	return cmd.Run()
}

func (f *npmFixture) inspect(t *testing.T, expected []string, id string) []byte {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(expected, f.writes) {
		t.Fatalf("writes = %v, want %v", f.writes, expected)
	}
	f.writes = nil
	f.blocked = false
	return bytes.Clone(f.stored[id])
}
