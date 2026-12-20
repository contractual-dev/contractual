// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/contractual-dev/contractual/native/packages/differs/core"
)

// Binding loopback is permitted in normal CI; the local coding sandbox may
// deny it. The controlled integration tests can then be run outside that sandbox.
func loopbackServer(t *testing.T, handler http.Handler) *httptest.Server {
	return localServer(t, handler, false)
}
func localServer(t *testing.T, handler http.Handler, tls bool) *httptest.Server {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		if os.IsPermission(err) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			t.Skipf("loopback listener blocked by sandbox: %v", err)
		}
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener = listener
	if tls {
		server.StartTLS()
	} else {
		server.Start()
	}
	t.Cleanup(server.Close)
	return server
}
func writeConfigTestFile(t *testing.T, name, value string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRemoteConfigLayersAndResolver(t *testing.T) {
	var mu sync.Mutex
	type request struct{ path, root, env, inherited string }
	requests := []request{}
	var base string
	server := loopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, request{r.URL.Path, r.Header.Get("X-Root"), r.Header.Get("X-Env"), r.Header.Get("X-Inherited")})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/yaml")
		switch r.URL.Path {
		case "/cfg/base.yaml":
			fmt.Fprintf(w, "extends: [./nested.yaml, minimal]\nrules: { info-license: error }\nresolve:\n  http:\n    headers:\n      - name: X-Inherited\n        matches: '%s/**'\n        value: parent\n  doNotResolveExamples: true\n", base)
		case "/cfg/nested.yaml":
			fmt.Fprint(w, "rules: { operation-description: warn }\n")
		case "/cfg/redirect.yaml":
			http.Redirect(w, r, "/other/base.yaml", http.StatusFound)
		case "/other/base.yaml":
			fmt.Fprint(w, "extends: [./nested.yaml]\n")
		case "/spec/schema.yaml":
			fmt.Fprint(w, "Thing: {type: string}\n")
		default:
			http.NotFound(w, r)
		}
	}))
	base = server.URL
	t.Setenv("BUNDLE_TEST_CONFIG_HEADER", "secret-value")
	path := writeConfigTestFile(t, "redocly.yaml", fmt.Sprintf("extends: [%s/cfg/base.yaml, %s/cfg/redirect.yaml, %s/cfg/base.yaml]\nrules: { info-license: warn }\nresolve:\n  http:\n    headers:\n      - name: X-Root\n        matches: '%s/**'\n        value: root\n      - name: X-Env\n        matches: '%s/**'\n        envVariable: BUNDLE_TEST_CONFIG_HEADER\n", base, base, base, base, base))
	layers, err := ConfigLayers(path)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, layer := range layers {
		if layer.Preset != "" {
			got = append(got, layer.Preset)
		} else {
			got = append(got, strings.TrimPrefix(layer.Source, base))
		}
	}
	want := []string{"/cfg/nested.yaml", "minimal", "/cfg/base.yaml", "/cfg/nested.yaml", "/cfg/redirect.yaml", "/cfg/nested.yaml", "minimal", "/cfg/base.yaml", path}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("layer order %v, want %v", got, want)
	}
	options := ConfigResolverOptions(layers)
	if options.DoNotResolveExamples || len(options.Headers) != 2 {
		t.Fatalf("root-only resolve options: %+v", options)
	}
	// The same root-only options are used for the actual bundle consumer's refs.
	spec := writeConfigTestFile(t, "api.yaml", fmt.Sprintf("openapi: 3.1.0\ninfo: {title: Example, version: 1.0.0}\npaths: {}\ncomponents:\n  schemas:\n    Root: {$ref: '%s/spec/schema.yaml#/Thing'}\n", base))
	doc, err := OpenWithOptions(spec, options)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := mergeBundleConfig(layers)
	if err != nil {
		t.Fatal(err)
	}
	result, err := bundleDocument(doc, merged)
	if err != nil {
		t.Fatal(err)
	}
	schemas := result.Root.Get("components").(*core.Object).Get("schemas").(*core.Object)
	if schemas.Get("Thing").(*core.Object).Get("type") != "string" {
		t.Fatalf("external schema was not bundled")
	}
	if len(result.Problems) != 0 {
		t.Fatalf("bundle problems: %+v", result.Problems)
	}
	assertRequests := func() {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		wantPaths := []string{"/cfg/base.yaml", "/cfg/nested.yaml", "/cfg/redirect.yaml", "/other/base.yaml", "/spec/schema.yaml"}
		var paths []string
		for _, req := range requests {
			paths = append(paths, req.path)
			if req.root != "root" || req.env != "secret-value" || req.inherited != "" {
				t.Errorf("request headers %+v", req)
			}
		}
		if !reflect.DeepEqual(paths, wantPaths) {
			t.Fatalf("source fetches %v, want %v", paths, wantPaths)
		}
		requests = nil
	}
	assertRequests()
	// Exercise the public Bundle consumer's actual CWD config discovery too.
	t.Chdir(filepath.Dir(path))
	direct, err := BundleWithDiagnostics(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !equalValue(direct.Root, result.Root) || len(direct.Problems) != 0 {
		t.Fatalf("public bundle differs from shared loader result")
	}
	assertRequests()
}

func TestRemoteConfigUnresolvedCycleTimeoutAndPlugin(t *testing.T) {
	var mu sync.Mutex
	requests := map[string]int{}
	server := loopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/yaml")
		switch r.URL.Path {
		case "/a.yaml":
			fmt.Fprint(w, "extends: [./b.yaml]\nrules: { info-contact: warn, info-license: error }\n")
		case "/b.yaml":
			fmt.Fprint(w, "extends: [./a.yaml]\nrules: { info-contact: error, operation-summary: warn }\n")
		case "/bad.yaml":
			fmt.Fprint(w, "rules: [\n")
		case "/denied.yaml":
			http.Error(w, "denied", 403)
		case "/slow.yaml":
			<-r.Context().Done()
		case "/file.yaml":
			fmt.Fprint(w, "extends: [file:///unreadable-local-config.yaml]\n")
		case "/plugin.yaml":
			fmt.Fprint(w, "plugins: [./plugin.mjs]\n")
		default:
			http.NotFound(w, r)
		}
	}))
	base := server.URL
	path := writeConfigTestFile(t, "redocly.yaml", fmt.Sprintf("extends: [%s/a.yaml, %s/denied.yaml, %s/missing.yaml, %s/bad.yaml, %s/slow.yaml, %s/file.yaml, %s/b.yaml]\n", base, base, base, base, base, base, base))
	layers, err := ConfigLayersWithOptions(path, Options{HTTPClient: &http.Client{Timeout: 200 * time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, layer := range layers {
		paths = append(paths, strings.TrimPrefix(layer.Source, base))
	}
	want := []string{"/b.yaml", "/a.yaml", "/file.yaml", "/a.yaml", "/b.yaml", path}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("ordered cycle layers %v, want %v", paths, want)
	}
	mu.Lock()
	for name, count := range requests {
		if count != 1 {
			t.Errorf("repeated fetch %s: %d", name, count)
		}
	}
	mu.Unlock()
	if len(ConfigResolverOptions(layers).Headers) != 0 {
		t.Fatal("unexpected inherited resolver options")
	}
	pluginPath := writeConfigTestFile(t, "redocly.yaml", fmt.Sprintf("extends: [%s/plugin.yaml]\nplugins: []\n", base))
	pluginLayers, err := ConfigLayers(pluginPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mergeBundleConfig(pluginLayers); err == nil || !strings.Contains(err.Error(), "executable plugins") {
		t.Fatalf("inherited executable plugin error: %v", err)
	}
	// The root config itself is required; the inherited loader's missing-source
	// behavior must not swallow an explicitly selected root error.
	_, err = ConfigLayers(base + "/missing.yaml")
	var re *ReferenceError
	if !errors.As(err, &re) || re.Kind != LoadDocument {
		t.Fatalf("root load error: %v", err)
	}
	_, err = ConfigLayers(base + "/bad.yaml")
	if !errors.As(err, &re) || re.Kind != ParseDocument {
		t.Fatalf("root parse error: %v", err)
	}
}

func TestConfigTransformsAndExecutableBoundary(t *testing.T) {
	// Redocly keeps inherited object options on severity-only overrides, and also
	// applies a global severity override to an existing version-specific rule.
	base := core.NewObject(core.Member{Key: "oas3_1Decorators", Value: core.NewObject(core.Member{Key: "info-override", Value: core.NewObject(core.Member{Key: "severity", Value: "error"})})})
	root := core.NewObject(core.Member{Key: "extends", Value: []any{"base.yaml"}}, core.Member{Key: "decorators", Value: core.NewObject(core.Member{Key: "info-override", Value: "off"})})
	merged, err := mergeBundleConfig([]ConfigLayer{{Values: base, Depth: 1}, {Values: root}})
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureSupportedBundleConfig(merged, "3.1.0"); err != nil {
		t.Fatalf("inactive decorator should not fail: %v", err)
	}
	path := writeConfigTestFile(t, "redocly.yaml", "extends: [recommended]\n")
	if err := os.MkdirAll(filepath.Join(filepath.Dir(path), "@theme"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "@theme", "plugin.mjs"), []byte("throw new Error('must not execute')"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ConfigLayers(path); err == nil || !strings.Contains(err.Error(), "executable plugins") {
		t.Fatalf("automatic plugin must fail explicitly: %v", err)
	}
}

func TestHTTPSConfigExtends(t *testing.T) {
	var base string
	server := localServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		switch r.URL.Path {
		case "/root.yaml":
			fmt.Fprintf(w, "extends: [./child.yaml]\nresolve:\n  http:\n    headers:\n      - name: X-Root\n        matches: '%s/**'\n        value: tls\n", base)
		case "/child.yaml":
			if r.Header.Get("X-Root") != "tls" {
				t.Error("HTTPS inherited fetch lacks root headers")
			}
			fmt.Fprint(w, "rules: { info-contact: error }\n")
		default:
			http.NotFound(w, r)
		}
	}), true)
	base = server.URL
	layers, err := ConfigLayersWithOptions(base+"/root.yaml", Options{HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 2 || layers[0].Source != base+"/child.yaml" || layers[0].Depth != 1 || layers[1].Depth != 0 {
		t.Fatalf("HTTPS layers: %+v", layers)
	}
}

func TestNestedConfigTransformMerge(t *testing.T) {
	base := core.NewObject(core.Member{Key: "decorators", Value: core.NewObject(core.Member{Key: "info-override", Value: "error"})})
	middle := core.NewObject(core.Member{Key: "extends", Value: []any{"base.yaml"}}, core.Member{Key: "oas3_1Decorators", Value: core.NewObject(core.Member{Key: "info-override", Value: "off"})})
	root := core.NewObject(core.Member{Key: "extends", Value: []any{"middle.yaml"}})
	// At the middle config's own public boundary the version-specific off wins.
	if err := ValidateConfigLayers([]ConfigLayer{{Depth: 1, Values: base}, {Values: middle}}, "3.1.0"); err != nil {
		t.Fatal(err)
	}
	// Its merged global error is reapplied when consumed at the next level.
	if err := ValidateConfigLayers([]ConfigLayer{{Depth: 2, Values: base}, {Depth: 1, Values: middle}, {Values: root}}, "3.1.0"); err == nil || !strings.Contains(err.Error(), "info-override") {
		t.Fatalf("nested effective transform: %v", err)
	}
}

func TestConfigRootNonObjectAndFragmentExtends(t *testing.T) {
	for _, value := range []string{"42", "true", "false", "[]", "[one,two]", "foo", "null", ""} {
		path := writeConfigTestFile(t, "redocly.yaml", value)
		layers, err := ConfigLayers(path)
		if err != nil || len(layers) != 1 || len(layers[0].Values.Keys()) != 0 {
			t.Fatalf("root config %q: %+v %v", value, layers, err)
		}
	}
	var base string
	server := loopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		switch r.URL.Path {
		case "/fragment.yaml":
			fmt.Fprint(w, "nested:\n  extends: [./base.yaml]\n  rules: { info-license: error }\nrules: { info-license: warn }\n")
		case "/base.yaml":
			fmt.Fprint(w, "rules: { info-contact: warn }\n")
		default:
			http.NotFound(w, r)
		}
	}))
	base = server.URL
	path := writeConfigTestFile(t, "redocly.yaml", fmt.Sprintf("extends: ['%s/fragment.yaml#/nested']\n", base))
	layers, err := ConfigLayers(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 3 || layers[0].Source != base+"/base.yaml" || layers[1].Pointer != "#/nested" || layers[1].Depth != 1 {
		t.Fatalf("fragment layers: %+v", layers)
	}
}

func TestRemoteAliasConfigValidation(t *testing.T) {
	requests := map[string]int{}
	var mu sync.Mutex
	server := loopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/yaml")
		switch r.URL.Path {
		case "/alias.yaml":
			fmt.Fprint(w, "extends: [./nested.yaml]\nrules: { info-license: error }\n")
		case "/nested.yaml":
			fmt.Fprint(w, "rules: { info-contact: warn }\n")
		case "/unknown.yaml":
			fmt.Fprint(w, "extends: [unknown]\n")
		case "/plugin.yaml":
			fmt.Fprint(w, "plugins: [./plugin.mjs]\n")
		default:
			http.NotFound(w, r)
		}
	}))
	base := server.URL
	probe := func(name string) ([]ConfigLayer, error) {
		path := writeConfigTestFile(t, "redocly.yaml", fmt.Sprintf("rules: { info-license: warn }\napis:\n  probe:\n    root: ./spec.yaml\n    extends: [%s/%s.yaml]\n", base, name))
		return ConfigLayers(path)
	}
	layers, err := probe("alias")
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 1 || layers[0].Values.Get("rules").(*core.Object).Get("info-license") != "warn" {
		t.Fatalf("alias governance leaked into root: %+v", layers)
	}
	if _, err := probe("missing"); err != nil {
		t.Fatal(err)
	}
	if _, err := probe("unknown"); err == nil || !strings.Contains(err.Error(), "no such built-in config") {
		t.Fatalf("invalid alias preset: %v", err)
	}
	if _, err := probe("plugin"); err == nil || !strings.Contains(err.Error(), "executable plugins") {
		t.Fatalf("alias plugin should fail: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if requests["/alias.yaml"] != 1 || requests["/nested.yaml"] != 1 {
		t.Fatalf("alias config requests: %v", requests)
	}
}

func TestRedirectHeadersRespectDestinationMatches(t *testing.T) {
	target := loopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Scope-Secret"); got != "" {
			t.Errorf("unmatched configured header leaked to redirect destination")
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("authorization leaked to redirect destination")
		}
		if got := r.Header.Get("X-Target"); got != "allowed" {
			t.Errorf("destination-specific header not applied")
		}
		w.Header().Set("Content-Type", "application/yaml")
		fmt.Fprint(w, "rules: {info-license: error}\n")
	}))
	source := loopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Scope-Secret") != "synthetic" || r.Header.Get("Authorization") != "synthetic-auth" {
			t.Error("matched source headers were not sent")
		}
		if r.Header.Get("X-Target") != "" {
			t.Error("destination-only header sent to source")
		}
		http.Redirect(w, r, target.URL+"/base.yaml", http.StatusFound)
	}))
	path := writeConfigTestFile(t, "redocly.yaml", fmt.Sprintf("extends: ['%s/redirect.yaml']\nresolve:\n  http:\n    headers:\n      - name: X-Scope-Secret\n        matches: '%s/**'\n        value: synthetic\n      - name: Authorization\n        matches: '%s/**'\n        value: synthetic-auth\n      - name: X-Target\n        matches: '%s/**'\n        value: allowed\n", source.URL, source.URL, source.URL, target.URL))
	layers, err := ConfigLayers(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 2 {
		t.Fatalf("redirected config failed to load: %v", layers)
	}
}
