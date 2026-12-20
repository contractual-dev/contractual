// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/contractual-dev/contractual/native/packages/types"
)

const (
	DefaultVersion = "0.0.0"
	VersionsFile   = "versions.json"
	SnapshotsDir   = "snapshots"
	ChangesetsDir  = "changesets"
	PreReleaseFile = "pre.json"
)

var SpecExtensions = []string{".yaml", ".yml", ".json"}

type BumpOperationResult struct {
	OldVersion string `json:"oldVersion"`
	NewVersion string `json:"newVersion"`
}

type VersionManager struct {
	mu           sync.RWMutex
	versionsPath string
	snapshotsDir string
	versions     *jsonObject
}

// Serialize registry mutations even when callers have independent manager
// instances for the same directory, and reload before updating on disk.
var registryWrites sync.Mutex

func NewVersionManager(contractualDir string) (*VersionManager, error) {
	manager := &VersionManager{
		versionsPath: filepath.Join(contractualDir, VersionsFile),
		snapshotsDir: filepath.Join(contractualDir, SnapshotsDir),
	}
	versions, err := manager.load()
	if err != nil {
		return nil, err
	}
	manager.versions = versions
	return manager, nil
}

func (m *VersionManager) load() (*jsonObject, error) {
	content, err := os.ReadFile(m.versionsPath)
	if os.IsNotExist(err) {
		return newObject(), nil
	}
	if err != nil {
		return nil, err
	}
	value, err := decodeJSON(content)
	if err != nil {
		message := err.Error()
		if errors.Is(err, os.ErrNotExist) || message == "EOF" || message == "unexpected EOF" {
			message = "Unexpected end of JSON input"
		}
		return nil, &VersionError{Message: "Failed to parse versions.json: " + message}
	}
	object, ok := value.(*jsonObject)
	invalid := &VersionError{Message: "Invalid versions.json format at " + m.versionsPath}
	if !ok {
		return nil, invalid
	}
	for _, name := range object.names {
		entry, ok := object.get(name).(*jsonObject)
		if !ok {
			return nil, invalid
		}
		if _, ok := entry.get("version").(string); !ok {
			return nil, invalid
		}
		// Older aggregate registry entries omitted the release timestamp.
		if released, present := entry.values["released"]; present {
			if _, ok := released.(string); !ok {
				return nil, invalid
			}
		}
	}
	return object, nil
}

func versionOf(versions *jsonObject, name string) (string, bool) {
	if entry, ok := versions.get(name).(*jsonObject); ok {
		version, exists := entry.get("version").(string)
		return version, exists
	}
	return "", false
}

func (m *VersionManager) GetVersion(name string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return versionOf(m.versions, name)
}

func validSnapshotName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

func (m *VersionManager) GetSnapshotPath(name string) (string, bool) {
	if !validSnapshotName(name) {
		return "", false
	}
	for _, ext := range SpecExtensions {
		path := filepath.Join(m.snapshotsDir, name+ext)
		if _, err := os.Stat(path); err == nil {
			return path, true
		}
	}
	return "", false
}

func (m *VersionManager) GetAllVersions() types.Object[string] {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make(types.Object[string], len(m.versions.names))
	for _, name := range m.versions.names {
		result[name], _ = versionOf(m.versions, name)
	}
	return result
}

// ContractNames returns registry keys in persisted order.
func (m *VersionManager) ContractNames() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.versions.keys()
}

func (m *VersionManager) Bump(name string, bump types.BumpType, specPath string) (BumpOperationResult, error) {
	registryWrites.Lock()
	defer registryWrites.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	versions, err := m.load()
	if err != nil {
		return BumpOperationResult{}, err
	}
	old, ok := versionOf(versions, name)
	if !ok {
		old = DefaultVersion
	}
	next, err := IncrementVersion(old, bump)
	if err != nil {
		return BumpOperationResult{}, err
	}
	if err := m.saveVersion(versions, name, next, specPath); err != nil {
		return BumpOperationResult{}, err
	}
	return BumpOperationResult{OldVersion: old, NewVersion: next}, nil
}

func (m *VersionManager) SetVersion(name, version, specPath string) error {
	if _, err := parseVersion(version, ""); err != nil {
		return err
	}
	registryWrites.Lock()
	defer registryWrites.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	versions, err := m.load()
	if err != nil {
		return err
	}
	return m.saveVersion(versions, name, version, specPath)
}

func timestamp() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func (m *VersionManager) saveVersion(versions *jsonObject, name, version, specPath string) error {
	if !validSnapshotName(name) {
		return &VersionError{Message: "Invalid contract name: " + name}
	}
	content, err := os.ReadFile(specPath)
	if err != nil {
		return err
	}
	ext := filepath.Ext(specPath)
	if ext == "" {
		ext = ".yaml"
	}
	snapshot := filepath.Join(m.snapshotsDir, name+ext)
	previous, err := os.ReadFile(snapshot)
	existed := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	entry, ok := versions.get(name).(*jsonObject)
	if !ok {
		entry = newObject()
	}
	entry.set("version", version)
	entry.set("released", timestamp())
	versions.set(name, entry)

	if err := writeFileAtomic(snapshot, content); err != nil {
		return err
	}
	if err := writeFileAtomic(m.versionsPath, formatJSON(versions, 2, false)); err != nil {
		// Restore the previous snapshot if committing the registry failed.
		var restoreErr error
		if existed {
			restoreErr = writeFileAtomic(snapshot, previous)
		} else {
			restoreErr = os.Remove(snapshot)
		}
		return errors.Join(err, restoreErr)
	}
	m.versions = versions
	return nil
}

// Write a complete file using a same-directory temporary file. Existing
// permissions are retained. Resolve existing symlinks as os.WriteFile would.
func writeFileAtomic(path string, content []byte) error {
	mode := os.FileMode(0666)
	existed := false
	if info, err := os.Stat(path); err == nil {
		existed = true
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot write non-regular file %s", path)
		}
		mode = info.Mode().Perm()
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		path = resolved
	} else if !os.IsNotExist(err) {
		return err
	}
	tempDir, err := os.MkdirTemp(filepath.Dir(path), ".contractual-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)
	file, err := os.OpenFile(filepath.Join(tempDir, "write"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if existed {
		err = file.Chmod(mode)
	}
	if err == nil {
		_, err = file.Write(content)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

type PreReleaseManager struct {
	path string
}

func NewPreReleaseManager(contractualDir string) *PreReleaseManager {
	return &PreReleaseManager{path: filepath.Join(contractualDir, PreReleaseFile)}
}

func (m *PreReleaseManager) IsActive() bool {
	_, err := os.Stat(m.path)
	return err == nil
}

func (m *PreReleaseManager) GetState() *types.PreReleaseState {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return nil
	}
	var state *types.PreReleaseState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil
	}
	return state
}

var preReleaseTagPattern = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9-]*$")

func (m *PreReleaseManager) Enter(tag string, versions *VersionManager) error {
	registryWrites.Lock()
	defer registryWrites.Unlock()
	if m.IsActive() {
		return &VersionError{Message: "Already in pre-release mode. Run 'pre exit' first."}
	}
	if !preReleaseTagPattern.MatchString(tag) {
		return &VersionError{Message: fmt.Sprintf("Invalid pre-release tag: %s. Must start with letter, contain only letters, numbers, and hyphens.", tag)}
	}
	state := newObject()
	state.set("tag", tag)
	state.set("enteredAt", timestamp())
	initial := newObject()
	versions.mu.RLock()
	for _, name := range versions.versions.keys() {
		version, _ := versionOf(versions.versions, name)
		initial.set(name, version)
	}
	versions.mu.RUnlock()
	state.set("initialVersions", initial)
	return writeFileAtomic(m.path, formatJSON(state, 2, false))
}

func (m *PreReleaseManager) Exit() error {
	registryWrites.Lock()
	defer registryWrites.Unlock()
	if !m.IsActive() {
		return &VersionError{Message: "Not in pre-release mode."}
	}
	return os.Remove(m.path)
}

func (m *PreReleaseManager) GetTag() (string, bool) {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return "", false
	}
	var state struct {
		Tag *string `json:"tag"`
	}
	if json.Unmarshal(data, &state) != nil || state.Tag == nil {
		return "", false
	}
	return *state.Tag, true
}
