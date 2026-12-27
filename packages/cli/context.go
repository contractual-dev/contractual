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
	if len(inv.Operands) != 1 || inv.Operands[0] == "" {
		out.Errorln("Error: contract context takes one local contract name")
		return 1
	}
	for _, key := range []string{"commit", "digest", "file"} {
		if value, set := inv.Options[key]; set && value == "" {
			out.Errorln("Error: --" + key + " needs a value")
			return 1
		}
	}
	if inv.String("file") != "" && !inv.Bool("json") {
		out.Errorln("Error: use --json to retrieve file content")
		return 1
	}
	ctx, err := action.ReadContractContext(r.Cwd, inv.Operands[0], inv.String("commit"), inv.String("digest"), inv.String("file"))
	if err != nil {
		out.Errorln("Error:", err)
		return 1
	}
	if inv.Bool("json") {
		if err := json.NewEncoder(out.Out).Encode(ctx); err != nil {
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
