// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/contractual-dev/contractual/packages/cli/arguments"
	"github.com/contractual-dev/contractual/packages/cli/commands"
)

// Keep the original top-level CLI and --json spellings byte-compatible.
func reportCommand(command string) bool {
	switch command {
	case "contract list", "contract lint", "contract breaking", "contract diff",
		"changeset plan", "changeset apply", "pre status", "release inspect",
		"release list", "release plan", "release publish", "release verify",
		"registry inspect", "registry diff", "registry list", "package export":
		return true
	}
	return false
}

func field(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// Grouped commands expose one envelope even when an operation fails before
// it can produce a result. Preserve typed command fields and native findings.
func runReport(inv arguments.Invocation, runtime commands.Runtime) int {
	var data, diag bytes.Buffer
	child := runtime
	child.Output.Out, child.Output.Err, child.Output.Color = &data, &diag, false
	code := dispatch(inv, child)
	var raw any
	decoder := json.NewDecoder(&data)
	decoder.UseNumber()
	err := decoder.Decode(&raw)
	report, object := raw.(map[string]any)
	if inv.Command == "contract list" {
		if code == 0 && err == nil {
			report = map[string]any{"contracts": raw}
			object = true
		} else {
			code = 2
		}
	}
	if !object || err != nil {
		report = map[string]any{}
		if code == 0 {
			code = 2
			fmt.Fprintln(&diag, "Command did not produce a JSON document")
		}
	}
	if report["reportVersion"] == nil {
		report["reportVersion"] = "1"
	}
	report["command"], report["success"] = inv.Command, code == 0
	findings, _ := report["findings"].([]any)
	if findings == nil {
		findings = []any{}
	}
	location := field(report, "contract", "name", "releaseId")
	if location == "" {
		location = inv.Command
	}
	if code != 0 {
		msg := field(report, "error", "message")
		if msg == "" {
			msg = strings.TrimSpace(diag.String())
		}
		if msg == "" {
			msg = "Unable to complete " + inv.Command
		}
		if diag.Len() == 0 {
			fmt.Fprintln(&diag, msg)
		}
		if len(findings) == 0 {
			kind := field(report, "code", "status")
			if kind == "" || kind == "complete" {
				kind = strings.ReplaceAll(inv.Command, " ", "-") + "-failed"
			}
			findings = append(findings, map[string]any{"code": kind, "location": location, "severity": "error", "message": msg})
		}
	}
	for _, item := range findings {
		finding, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if field(finding, "location") == "" {
			value := field(finding, "pointer", "path", "contract", "name")
			if value == "" {
				value = location
			}
			finding["location"] = value
		}
		if field(finding, "severity") == "" {
			value := field(finding, "classification", "level")
			if value == "" {
				value = "error"
			}
			finding["severity"] = value
		}
	}
	report["findings"] = findings
	if report["truncated"] != true {
		report["total"] = len(findings)
	}
	if diag.Len() > 0 {
		fmt.Fprint(runtime.Output.Err, diag.String())
	}
	if err := json.NewEncoder(runtime.Output.Out).Encode(report); err != nil {
		runtime.Output.Errorln("Error writing JSON report:", err)
		return 2
	}
	return code
}
