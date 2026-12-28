// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// Request describes a read. Locked requests carry the native npm archive
// identity, so a registry cannot substitute a different file at that version.
type Request struct {
	Name, Selector      string
	Resolved, Integrity string
}

func ValidateName(name string) bool {
	return len(name) <= 214 && scopedName.MatchString(name)
}

func Exact(version string) bool {
	if len(version) > 256 {
		return false
	}
	_, err := semver.StrictNewVersion(version)
	return err == nil
}

func versionCore(v *semver.Version) string {
	return fmt.Sprintf("%d.%d.%d", v.Major(), v.Minor(), v.Patch())
}

// SelectVersion is for inspection only. npm owns install and update decisions.
// Each comparator group opts in to prereleases only on the explicitly named
// major.minor.patch tuple. Strict exact requests never widen to a range.
func SelectVersion(selector string, available []string) (string, error) {
	if selector == "" || len(selector) > semver.MaxConstraintLen {
		return "", errors.New("invalid version selector")
	}
	if Exact(selector) {
		for _, v := range available {
			if selector == v {
				return v, nil
			}
		}
		return "", fmt.Errorf("version %s unavailable", selector)
	}
	var best *semver.Version
	for _, group := range strings.Split(selector, "||") {
		terms := strings.Fields(group)
		if len(terms) == 0 {
			return "", errors.New("empty version range")
		}
		prerelease := map[string]bool{}
		comparators := make([]string, 0, len(terms))
		for _, raw := range terms {
			// npm treats * as a no-op within an AND group, even when another
			// comparator explicitly permits a prerelease below 0.0.0.
			if raw == "*" {
				continue
			}
			term := raw
			for _, op := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
				if rest, found := strings.CutPrefix(term, op); found {
					term = rest
					break
				}
			}
			v, err := semver.StrictNewVersion(term)
			if err != nil {
				return "", errors.New("expected a full semantic version or range")
			}
			if v.Prerelease() != "" {
				prerelease[versionCore(v)] = true
			}
			if v.Major() == 0 && v.Minor() == 0 && v.Patch() == 0 {
				// npm drops a >=0.0.0 lower bound. Masterminds also drops
				// the upper bound of ~0.0.0, which would allow any major.
				switch {
				case strings.HasPrefix(raw, "~"):
					if v.Prerelease() != "" {
						comparators = append(comparators, ">="+term)
					}
					comparators = append(comparators, "<0.1.0-0")
					continue
				case v.Prerelease() == "" && strings.HasPrefix(raw, "^"):
					comparators = append(comparators, "<0.0.1-0")
					continue
				case v.Prerelease() == "" && strings.HasPrefix(raw, ">="):
					continue
				}
			}
			comparators = append(comparators, raw)
		}
		if len(comparators) == 0 {
			comparators = append(comparators, "*")
		}
		constraint, err := semver.NewConstraint(strings.Join(comparators, " "))
		if err != nil {
			return "", errors.New("invalid version range")
		}
		for _, raw := range available {
			v, err := semver.StrictNewVersion(raw)
			if err != nil || (v.Prerelease() != "" && !prerelease[versionCore(v)]) || !constraint.Check(v) {
				continue
			}
			if best == nil || best.LessThan(v) || best.Equal(v) && best.Original() < raw {
				best = v
			}
		}
	}
	if best == nil {
		return "", errors.New("no matching version available")
	}
	return best.Original(), nil
}

// Locked reads a direct dependency from npm's package-lock v2 or v3. This is
// deliberately not an installer, backtracking solver or workspace linker.
func Locked(name string, manifest, lock []byte) (Request, error) {
	var root, data map[string]json.RawMessage
	var version int
	var packages map[string]map[string]json.RawMessage
	if !ValidateName(name) || !decode(string(manifest), &root) || !decode(string(lock), &data) ||
		json.Unmarshal(data["lockfileVersion"], &version) != nil || (version != 2 && version != 3) ||
		json.Unmarshal(data["packages"], &packages) != nil {
		return Request{}, errors.New("expected package.json and package-lock.json v2 or v3")
	}
	var selector string
	for _, key := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		var declared, pinned map[string]string
		if value := root[key]; value != nil && json.Unmarshal(value, &declared) != nil {
			return Request{}, errors.New("invalid package dependency")
		}
		if value := packages[""][key]; value != nil && json.Unmarshal(value, &pinned) != nil {
			return Request{}, errors.New("invalid locked dependency")
		}
		if pinned[name] != declared[name] || declared[name] != "" && selector != "" {
			return Request{}, errors.New("stale or ambiguous npm dependency")
		}
		if declared[name] != "" {
			selector = declared[name]
		}
	}
	dep := packages["node_modules/"+name]
	pin := Request{Name: name}
	var packageName string
	if selector == "" || dep["link"] != nil ||
		dep["name"] != nil && (json.Unmarshal(dep["name"], &packageName) != nil || packageName != name) ||
		json.Unmarshal(dep["version"], &pin.Selector) != nil || !Exact(pin.Selector) ||
		json.Unmarshal(dep["resolved"], &pin.Resolved) != nil || pin.Resolved == "" ||
		json.Unmarshal(dep["integrity"], &pin.Integrity) != nil || pin.Integrity == "" {
		return Request{}, errors.New("expected a directly locked npm artifact with integrity")
	}
	if _, err := SelectVersion(selector, []string{pin.Selector}); err != nil {
		return Request{}, errors.New("npm lock does not satisfy the declared dependency")
	}
	return pin, nil
}
