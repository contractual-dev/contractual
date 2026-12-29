// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/contractual-dev/contractual/packages/differs/core"
)

// ReferenceErrorKind distinguishes a missing pointer from an unreadable or
// malformed source document. Callers can use errors.As to inspect failures.
type ReferenceErrorKind string

const (
	MissingPointer    ReferenceErrorKind = "missing-pointer"
	LoadDocument      ReferenceErrorKind = "load-document"
	ParseDocument     ReferenceErrorKind = "parse-document"
	InvalidReference  ReferenceErrorKind = "invalid-reference"
	CircularReference ReferenceErrorKind = "circular-reference"
)

type ReferenceError struct {
	Kind   ReferenceErrorKind
	Source string
	Ref    string
	Err    error
}

func (e *ReferenceError) Error() string {
	if e.Err == nil {
		return "Can't resolve $ref"
	}
	return e.Err.Error()
}
func (e *ReferenceError) Unwrap() error { return e.Err }

// Document is an ordered authored OpenAPI document and its reference loader.
// Source is an absolute canonical file path or HTTP(S) URL.
type Document struct {
	Source   string
	Root     *core.Object
	resolver *documentLoader
}

// Target identifies a resolved reference's canonical source and JSON pointer.
// Chain records composition hops with $ref siblings, ordered outermost first.
// Root is nil when the target document is a scalar or an array.
type Target struct {
	Source  string
	Pointer string
	Value   any
	Root    *core.Object
	Chain   []Target
}

func (t Target) Effective() Target {
	if len(t.Chain) > 0 {
		return t.Chain[0]
	}
	return t
}

type Header struct {
	Name        string
	Matches     string
	Value       string
	EnvVariable string
}
type Options struct {
	HTTPClient           *http.Client
	Headers              []Header
	DoNotResolveExamples bool
	// PreserveEmptyKeys distinguishes the root (#) from an empty key (#/).
	// The legacy Redocly resolver ignores empty pointer segments.
	PreserveEmptyKeys bool
}

type loadedDocument struct {
	value  any
	object *core.Object
}
type documentLoader struct {
	docs     map[string]loadedDocument
	failures map[string]error
	options  Options
}

// Open loads an authored OpenAPI root; it does not apply bundle transformations.
func Open(specPath string) (*Document, error) {
	options, err := loadResolverOptions()
	if err != nil {
		return nil, err
	}
	return OpenWithOptions(specPath, options)
}
func OpenWithOptions(specPath string, options Options) (*Document, error) {
	source, err := canonicalSource("", specPath)
	if err != nil {
		return nil, err
	}
	loader := &documentLoader{docs: map[string]loadedDocument{}, failures: map[string]error{}, options: options}
	value, err := loader.load(source, true)
	if err != nil {
		return nil, err
	}
	if value.object == nil {
		return nil, fmt.Errorf("Document must be JSON object, got %s", jsonType(value.value))
	}
	return &Document{Source: source, Root: value.object, resolver: loader}, nil
}

// Resolve follows ref chains and returns the final target and composition hops.
// fromSource can be empty to refer to the root document.
func (d *Document) Resolve(ref, fromSource string) (Target, error) {
	if fromSource == "" {
		fromSource = d.Source
	}
	return d.resolver.resolve(ref, fromSource, map[string]bool{})
}

// ResolveDirect resolves a single reference without following a target's own ref.
func (d *Document) ResolveDirect(ref, fromSource string) (Target, error) {
	if fromSource == "" {
		fromSource = d.Source
	}
	return d.resolver.direct(ref, fromSource, map[string]bool{})
}

func (l *documentLoader) resolve(ref, source string, active map[string]bool) (Target, error) {
	requestID := "ref:" + source + "\x00" + ref
	if active[requestID] {
		return Target{}, &ReferenceError{Kind: CircularReference, Source: source, Ref: ref, Err: fmt.Errorf("Self-referencing circular pointer")}
	}
	active[requestID] = true
	defer delete(active, requestID)
	target, err := l.direct(ref, source, active)
	if err != nil {
		return Target{}, err
	}
	object, ok := target.Value.(*core.Object)
	if !ok {
		return target, nil
	}
	next, ok := object.Get("$ref").(string)
	if !ok {
		return target, nil
	}
	id := target.Source + target.Pointer
	if active[id] {
		return Target{}, &ReferenceError{Kind: CircularReference, Source: source, Ref: ref, Err: fmt.Errorf("Self-referencing circular pointer")}
	}
	active[id] = true
	defer delete(active, id)
	resolved, err := l.resolve(next, target.Source, active)
	if err != nil {
		return Target{}, err
	}
	if len(object.Keys()) > 1 {
		resolved.Chain = append([]Target{target}, resolved.Chain...)
	}
	return resolved, nil
}

func (l *documentLoader) direct(ref, source string, active map[string]bool) (Target, error) {
	base, fragment, hasFragment := strings.Cut(ref, "#")
	targetSource := source
	if base != "" {
		var err error
		targetSource, err = canonicalSource(source, base)
		if err != nil {
			return Target{}, &ReferenceError{Kind: InvalidReference, Source: source, Ref: ref, Err: err}
		}
	}
	loaded, err := l.load(targetSource, false)
	if err != nil {
		return Target{}, err
	}
	result := Target{Source: targetSource, Pointer: "#/", Value: loaded.value, Root: loaded.object}
	if l.options.PreserveEmptyKeys {
		result.Pointer = "#"
	}
	if !hasFragment || fragment == "" || fragment == "/" && !l.options.PreserveEmptyKeys {
		return result, nil
	}
	if !strings.HasPrefix(fragment, "/") {
		anchor, err := url.PathUnescape(fragment)
		if err != nil {
			anchor = fragment
		}
		if value, pointer, ok := findAnchor(loaded.value, anchor, "#/"); ok {
			result.Value = value
			result.Pointer = pointer
			return result, nil
		}
		return Target{}, &ReferenceError{Kind: MissingPointer, Source: targetSource, Ref: ref}
	}
	for _, part := range strings.Split(strings.TrimPrefix(fragment, "/"), "/") {
		// The Redocly pointer parser filters empty segments.
		if part == "" && !l.options.PreserveEmptyKeys {
			continue
		}
		token, err := url.PathUnescape(part)
		if err != nil {
			token = part
		}
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		value, ok := lookup(result.Value, token)
		if !ok {
			if object, isObj := result.Value.(*core.Object); isObj {
				if nested, hasRef := object.Get("$ref").(string); hasRef {
					resolved, e := l.resolve(nested, result.Source, active)
					if e != nil {
						return Target{}, e
					}
					result = resolved
					value, ok = lookup(result.Value, token)
				}
			}
		}
		if !ok {
			return Target{}, &ReferenceError{Kind: MissingPointer, Source: targetSource, Ref: ref}
		}
		result.Value = value
		if l.options.PreserveEmptyKeys {
			result.Pointer = core.JoinPath(result.Pointer, token)
		} else {
			result.Pointer = appendPointer(result.Pointer, token)
		}
	}
	return result, nil
}

// AuthoredPointer returns the deepest existing owner of a lint diagnostic.
// A missing field belongs to its containing object. Inspect the original
// document without fetching or following any additional references.
func (d *Document) AuthoredPointer(source, pointer string) string {
	doc := d.resolver.docs[source]
	if pointer == "#/" && !d.resolver.options.PreserveEmptyKeys {
		return ""
	}
	for strings.HasPrefix(pointer, "#/") {
		if _, ok := atPointer(doc.value, pointer); ok {
			return pointer[1:]
		}
		pointer = pointer[:strings.LastIndexByte(pointer, '/')]
	}
	return ""
}

func lookup(value any, key string) (any, bool) {
	switch value := value.(type) {
	case *core.Object:
		return value.Lookup(key)
	case []any:
		i, e := strconv.Atoi(key)
		if e == nil && i >= 0 && i < len(value) {
			return value[i], true
		}
	}
	return nil, false
}
func appendPointer(pointer, key string) string {
	key = strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
	if pointer == "#/" {
		return pointer + key
	}
	return pointer + "/" + key
}
func findAnchor(value any, name, pointer string) (any, string, bool) {
	switch value := value.(type) {
	case *core.Object:
		if anchor, ok := value.Get("$anchor").(string); ok && anchor == name {
			return value, pointer, true
		}
		for _, key := range value.Keys() {
			if v, p, ok := findAnchor(value.Get(key), name, appendPointer(pointer, key)); ok {
				return v, p, true
			}
		}
	case []any:
		for i, v := range value {
			if v, p, ok := findAnchor(v, name, appendPointer(pointer, strconv.Itoa(i))); ok {
				return v, p, true
			}
		}
	}
	return nil, "", false
}

func canonicalSource(base, ref string) (string, error) {
	if ref == "" {
		return base, nil
	}
	if fileURL := strings.HasPrefix(ref, "file://"); fileURL {
		if isRemoteSource(base) {
			return "", fmt.Errorf("A remote document can't reference %s, which is a local file.", ref)
		}
		u, err := url.Parse(ref)
		if err != nil {
			return "", err
		}
		if u.Host != "" && u.Host != "localhost" {
			return "", fmt.Errorf("unsupported file URL host: %s", u.Host)
		}
		return filepath.Abs(filepath.FromSlash(u.Path))
	}
	if isRemoteSource(ref) {
		u, e := url.Parse(ref)
		if e != nil {
			return "", e
		}
		u.Fragment = ""
		return u.String(), nil
	}
	if isRemoteSource(base) {
		b, e := url.Parse(base)
		if e != nil {
			return "", e
		}
		r, e := url.Parse(ref)
		if e != nil {
			return "", e
		}
		target := b.ResolveReference(r)
		if !isHTTP(target.String()) {
			return "", fmt.Errorf("unsupported reference scheme: %s", target.Scheme)
		}
		target.Fragment = ""
		return target.String(), nil
	}
	if filepath.IsAbs(ref) {
		return filepath.Clean(ref), nil
	}
	if base != "" {
		return filepath.Abs(filepath.Join(filepath.Dir(base), ref))
	}
	return filepath.Abs(ref)
}
func isHTTP(source string) bool {
	return strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://")
}

// Data documents also originate outside the local-file resolver boundary.
func isRemoteSource(source string) bool {
	return isHTTP(source) || strings.HasPrefix(source, "data:")
}

func (l *documentLoader) load(source string, isRoot bool) (loadedDocument, error) {
	if d, ok := l.docs[source]; ok {
		return d, nil
	}
	if e, ok := l.failures[source]; ok {
		return loadedDocument{}, e
	}
	data, mime, err := l.read(source)
	if err != nil {
		r := &ReferenceError{Kind: LoadDocument, Source: source, Err: err}
		l.failures[source] = r
		return loadedDocument{}, r
	}
	var value any
	if isRoot || isDocumentExtension(source) || strings.Contains(mime, "json") || strings.Contains(mime, "yaml") || strings.Contains(mime, "openapi") {
		value, err = Parse(data)
	} else {
		value = string(data)
	}
	if err != nil {
		r := &ReferenceError{Kind: ParseDocument, Source: source, Err: FormatParseError(source, data, err)}
		l.failures[source] = r
		return loadedDocument{}, r
	}
	object, _ := value.(*core.Object)
	result := loadedDocument{value: value, object: object}
	l.docs[source] = result
	return result, nil
}
func isDocumentExtension(source string) bool {
	if u, e := url.Parse(source); e == nil && u.Scheme != "" {
		source = u.Path
	}
	switch strings.ToLower(filepath.Ext(source)) {
	case ".json", ".yaml", ".yml":
		return true
	}
	return false
}

const defaultHTTPTimeout = 30 * time.Second

// httpClient uses a request-scoped copy so redirect handling never mutates a
// caller-supplied client or transport. Re-check configured URL patterns on
// redirects: the standard client can otherwise copy arbitrary custom headers
// with secret values to an unrelated destination.
func (l *documentLoader) httpClient() *http.Client {
	var client http.Client
	if l.options.HTTPClient != nil {
		client = *l.options.HTTPClient
	}
	if client.Timeout <= 0 {
		client.Timeout = defaultHTTPTimeout
	}
	if len(l.options.Headers) == 0 {
		return &client
	}
	redirectPolicy := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		for _, header := range l.options.Headers {
			req.Header.Del(header.Name)
		}
		l.applyHeaders(req)
		if redirectPolicy != nil {
			return redirectPolicy(req, via)
		}
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		return nil
	}
	return &client
}
func (l *documentLoader) applyHeaders(req *http.Request) {
	for _, header := range l.options.Headers {
		if !matchHeader(req.URL.String(), header.Matches) {
			continue
		}
		value := header.Value
		if header.EnvVariable != "" {
			value = os.Getenv(header.EnvVariable)
		}
		req.Header.Set(header.Name, value)
	}
}

func (l *documentLoader) read(source string) ([]byte, string, error) {
	if isHTTP(source) {
		client := l.httpClient()
		req, err := http.NewRequest(http.MethodGet, source, nil)
		if err != nil {
			return nil, "", err
		}
		l.applyHeaders(req)
		response, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, "", fmt.Errorf("Failed to load %s: %s", source, response.Status)
		}
		data, err := io.ReadAll(response.Body)
		return data, response.Header.Get("Content-Type"), err
	}
	if strings.HasPrefix(source, "data:") {
		header, body, ok := strings.Cut(strings.TrimPrefix(source, "data:"), ",")
		if !ok {
			return nil, "", fmt.Errorf("invalid data URL")
		}
		if strings.HasSuffix(header, ";base64") {
			data, err := base64.StdEncoding.DecodeString(body)
			return data, strings.TrimSuffix(header, ";base64"), err
		}
		decoded, err := url.PathUnescape(body)
		return []byte(decoded), header, err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) && os.IsNotExist(err) {
			return nil, "", fmt.Errorf("ENOENT: no such file or directory '%s'", source)
		}
	}
	return data, "", err
}

func jsonType(value any) string {
	if value == core.Undefined {
		return "undefined"
	}
	switch value.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case nil, *core.Object, []any:
		return "object"
	}
	if _, ok := core.AsNumber(value); ok {
		return "number"
	}
	return "object"
}
