// SPDX-License-Identifier: Apache-2.0

package changesets

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/Masterminds/semver/v3"
	"github.com/contractual-dev/contractual/native/packages/types"
)

// VersionError describes a failed version operation.
type VersionError struct {
	Message  string
	Version  string
	BumpType types.BumpType
}

func (e *VersionError) Error() string { return e.Message }

const maxSafeInteger = 9007199254740991

func parseVersion(version string, bump types.BumpType) (*semver.Version, error) {
	if len(utf16.Encode([]rune(version))) > 256 {
		return nil, &VersionError{"Invalid semver version: " + version, version, bump}
	}
	parsed, err := semver.StrictNewVersion(strings.TrimPrefix(trimSpace(version), "v"))
	if err != nil ||
		parsed.Major() > maxSafeInteger || parsed.Minor() > maxSafeInteger || parsed.Patch() > maxSafeInteger {
		return nil, &VersionError{"Invalid semver version: " + version, version, bump}
	}
	return parsed, nil
}

// IncrementVersion uses npm-semver's prerelease promotion rules.
func IncrementVersion(version string, bump types.BumpType) (string, error) {
	parsed, err := parseVersion(version, bump)
	if err != nil {
		return "", err
	}
	major, minor, patch := parsed.Major(), parsed.Minor(), parsed.Patch()
	pre := parsed.Prerelease() != ""
	switch bump {
	case types.BumpMajor:
		if !pre || minor != 0 || patch != 0 {
			major++
		}
		minor, patch = 0, 0
	case types.BumpMinor:
		if !pre || patch != 0 {
			minor++
		}
		patch = 0
	case types.BumpPatch:
		if !pre {
			patch++
		}
	default:
		return "", &VersionError{fmt.Sprintf("Failed to increment version %s with type %s", version, bump), version, bump}
	}
	return fmt.Sprintf("%d.%d.%d", major, minor, patch), nil
}

// IncrementVersionWithPreRelease increments the existing counter when its tag
// matches, otherwise it starts a prerelease on the normally incremented version.
// An empty (or omitted) tag means a normal increment.
func IncrementVersionWithPreRelease(version string, bump types.BumpType, tags ...string) (string, error) {
	parsed, err := parseVersion(version, bump)
	if err != nil {
		return "", err
	}
	tag := ""
	if len(tags) > 0 {
		tag = tags[0]
	}
	parts := strings.Split(parsed.Prerelease(), ".")
	// npm-semver converts numeric identifiers below MAX_SAFE_INTEGER into
	// numbers, so they cannot strictly equal a supplied string tag.
	if tag != "" && parts[0] == tag && !numericPrerelease(parts[0]) {
		incremented := false
		for i := len(parts) - 1; i >= 0; i-- {
			if numericPrerelease(parts[i]) {
				number, _ := strconv.ParseUint(parts[i], 10, 64)
				parts[i] = strconv.FormatUint(number+1, 10)
				incremented = true
				break
			}
		}
		if !incremented {
			parts = append(parts, "0")
		}
		if len(parts) < 2 || !jsNumberString(parts[1]) {
			parts = []string{tag, "0"}
		}
		return fmt.Sprintf("%d.%d.%d-%s", parsed.Major(), parsed.Minor(), parsed.Patch(), strings.Join(parts, ".")), nil
	}
	base, err := IncrementVersion(version, bump)
	if err != nil || tag == "" {
		return base, err
	}
	return base + "-" + tag + ".0", nil
}

func digitsOnly(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func numericPrerelease(value string) bool {
	number, err := strconv.ParseUint(value, 10, 64)
	return digitsOnly(value) && err == nil && number < maxSafeInteger
}

// npm uses isNaN on the identifier immediately after the tag. Numeric
// strings (including exponent notation and radix prefixes) pass this check.
var jsNumericIdentifier = regexp.MustCompile(`^(?:-?(?:[0-9]+(?:[eE]-?[0-9]+)?|Infinity)|0[xX][0-9a-fA-F]+|0[bB][01]+|0[oO][0-7]+)$`)

func jsNumberString(value string) bool {
	return jsNumericIdentifier.MatchString(value)
}
