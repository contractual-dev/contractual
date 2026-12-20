// SPDX-License-Identifier: Apache-2.0

package changesets

import "github.com/contractual-dev/contractual/native/packages/internal/yamldiagnostics"

// Adapt the common end-of-input diagnostic to the spec updater's issue shape.
func incompleteYAML(source string) (*yamlIssue, string) {
	issue := yamldiagnostics.Incomplete(source)
	if issue == nil {
		return nil, ""
	}
	return &yamlIssue{issue.Code, issue.Line, issue.Column}, issue.Message
}
