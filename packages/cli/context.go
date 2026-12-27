// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"fmt"

	"github.com/contractual-dev/contractual/packages/cli/action"
	"github.com/contractual-dev/contractual/packages/cli/arguments"
	"github.com/contractual-dev/contractual/packages/cli/commands"
)

func contractContext(inv arguments.Invocation, r commands.Runtime) int {
	out := r.Output
	format := inv.String("format")
	machine := format == "json" || inv.Bool("json")
	fail := func(message string) int {
		out.Errorln("Error:", message)
		if machine {
			if err := json.NewEncoder(out.Out).Encode(map[string]any{
				"reportVersion": "1", "command": "contract context", "success": false, "error": message,
			}); err != nil {
				out.Errorln("Error:", err)
			}
		}
		return 1
	}
	if format != "json" && format != "text" {
		return fail("--format must be text or json")
	}
	if len(inv.Operands) != 1 || inv.Operands[0] == "" {
		return fail("contract context takes one local contract name")
	}
	for _, key := range []string{"commit", "digest", "file"} {
		if value, set := inv.Options[key]; set && value == "" {
			return fail("--" + key + " needs a value")
		}
	}
	if inv.String("file") != "" && !machine {
		return fail("use --format json to retrieve file content")
	}
	ctx, err := action.ReadContractContext(r.Cwd, inv.Operands[0], inv.String("commit"), inv.String("digest"), inv.String("file"))
	if err != nil {
		return fail(err.Error())
	}
	if machine {
		report := struct {
			Success bool `json:"success"`
			*action.ContractContext
		}{true, ctx}
		if err := json.NewEncoder(out.Out).Encode(report); err != nil {
			out.Errorln("Error:", err)
			return 1
		}
		return 0
	}
	out.Println(ctx.Contract.Name, ctx.Contract.Version, ctx.Contract.Type, ctx.Contract.Entrypoint)
	out.Println("Git commit", ctx.Commit)
	out.Println("Payload SHA-256", ctx.Digest)
	out.Println("Declared providers", fmt.Sprintf("%q", ctx.Declared.Providers))
	out.Println("Declared consumers", fmt.Sprintf("%q", ctx.Declared.Consumers))
	for _, op := range ctx.Operations {
		out.Println(fmt.Sprintf("%q", op.Method+" "+op.Path))
	}
	for _, path := range ctx.IndirectPaths {
		out.Println("Referenced Path Item", fmt.Sprintf("%q", path))
	}
	for _, file := range ctx.Files {
		out.Println(file["role"], file["path"], file["sha256"])
	}
	return 0
}
