// SPDX-License-Identifier: Apache-2.0

package arguments

// Help returns the CLI help text for a registered command path.
func Help(command string) string { return helpText[command] }

// Keep the current command usage, flag spelling and wrapping stable.
var helpText = map[string]string{
	"changeset apply": `Usage: contractual changeset apply [-y] [--format text|json]

  -h, --help  display help for command
`,
	"changeset plan": `Usage: contractual changeset plan [--format text|json]

  -h, --help  display help for command
`,
	"changeset add": `Usage: contractual changeset add --contract <name> --bump <level> --message <summary>

  -h, --help  display help for command
`,
	"release verify": `Usage: contractual release verify <archive> [--format text|json]

  -h, --help  display help for command
`,
	"release plan": `Usage: contractual release plan [release-id] [--format text|json]

  -h, --help  display help for command
`,
	"release publish": `Usage: contractual release publish [release-id] [--format text|json]

  -h, --help  display help for command
`,
	"release inspect": `Usage: contractual release inspect <release-id> [--format text|json]

  -h, --help  display help for command
`,
	"release list": `Usage: contractual release list [--format text|json]

  -h, --help  display help for command
`,
	"package export": `Usage: contractual package export <name> --output <path> [--format text|json]

  -h, --help  display help for command
`,
	"package init": `Usage: contractual package init <name> --package-name <@scope/name> [-y]

  -h, --help  display help for command
`,
	"contract sync": `Usage: contractual contract sync <name> | --all

  -h, --help  display help for command
`,
	"contract remove": `Usage: contractual contract remove <name> [--destination <path>]

  -h, --help  display help for command
`,
	"contract lint": `Usage: contractual contract lint <name> [--format text|json] [--fail-on-warn]

  -h, --help  display help for command
`,
	"": `Usage: contractual <group> <action> [target] [options]
       contractual [options] [command]

Schema contract lifecycle orchestrator

Options:
  -V, --version       output the version number
  -h, --help          display help for command

Commands:
  init [options]      Initialize Contractual in this repository
  project             Initialize or inspect the current project
  contract            Manage contracts
  lint [options]      Lint all configured contracts
  diff [options]      Show all changes between current specs and last versioned
                      snapshots
  breaking [options]  Detect breaking changes against last snapshot
  changeset           Create changeset from detected changes
  version [options]   Consume changesets and bump versions
  pre                 Manage pre-release versions
  package             Prepare a local package or export its files
  release             Inspect approvals and deliver approved packages
  registry            Inspect or compare verified npm contracts
  status              Show current versions and pending changesets
  help [command]      display help for command
`,
	"init": `Usage: contractual init [options]

Initialize Contractual in this repository

Options:
  -V, --initial-version <version>  Initial version for contracts
  --versioning <mode>              Versioning mode: independent, fixed
  -y, --yes                        Skip prompts and use defaults
  --force                          Reinitialize existing project
  -h, --help                       display help for command
`,
	"project": `Usage: contractual project [options] [command]

Initialize or inspect the current project

Options:
  -h, --help        display help for command

Commands:
  init [options]    Register the first local contract
  status [options]  Inspect local contracts and service references
  help [command]    display help for command
`,
	"project init": `Usage: contractual project init [options]

Register the first contract in .contractual/contracts/<name>

Options:
  -n, --name <name>            Contract directory name
  --initial-version <version>  Initial version (required with --yes)
  --package-name <name>        Opt in to npm with a scoped package name
  -y, --yes                    Skip prompts
  -h, --help                   display help for command
`,
	"project status": `Usage: contractual project status [options]

Inspect local contracts and service references

Options:
  --format <format>  Output format: text or json (default: "text")
  -h, --help         display help for command
`,
	"contract": `Usage: contractual contract [options] [command]

Manage contracts

Options:
  -h, --help             display help for command

Commands:
  add [options]             Register a local contract
  breaking [options] <name>  Fail on breaking changes to a working contract
  context [options] <name>   Inspect one contract at a Git commit
  diff [options] <name>      Compare a working contract with Git history
  remove <name>             Remove a contract from the workspace
  lint [options] <name>     Validate the contract and local references
  sync <name> | --all       Repair managed version fields
  list [options] [name]     List contracts (optionally filter by name)
  help [command]            display help for command
`,
	"contract add": `Usage: contractual contract add [options]

Register a local contract in .contractual/contracts/<name>
Legacy projects use --path, --type and --skip-validation.

Options:
  -n, --name <name>            Contract name
  -t, --type <type>            Contract type: openapi, asyncapi, json-schema,
                               odcs
  -p, --path <path>            Path to spec file
  --initial-version <version>  Initial version (required with --yes in a workspace)
  --package-name <name>        Opt in to npm with a scoped package name
  --skip-validation            Skip spec validation
  -y, --yes                    Skip prompts and use defaults
  -h, --help                   display help for command
`,
	"contract diff": `Usage: contractual contract diff [options] <name>

Compare working files with this contract's latest approval on the release branch.
Completed comparisons exit 0, including breaking changes. Errors exit 2.

Options:
  --since <revision>  Local branch, tag, full commit SHA or release ID
  --format <format>   Output format: text or json (default: "text")
  -h, --help          display help for command
`,
	"contract breaking": `Usage: contractual contract breaking [options] <name>

Compare working files with this contract's latest approval on the release branch.
Exit 1 on breaking changes and 2 if the comparison cannot be performed.

Options:
  --since <revision>  Local branch, tag, full commit SHA or release ID
  --format <format>   Output format: text or json (default: "text")
  -h, --help          display help for command
`,
	"contract context": `Usage: contractual contract context [options] <name>

Read the committed contract, operation index and declared services offline.
The default is HEAD. Local edits and installed packages are ignored.

Options:
  --commit <sha>     Full local Git commit ID
  --digest <sha256>  Fail unless the selected payload has this digest
  --file <path>      Include one selected UTF-8 file (JSON output only)
  --format <format>  Output format: text or json (default: text)
  --json             Alias for --format json
  -h, --help         display help for command
`,
	"contract list": `Usage: contractual contract list [options] [name]

List contracts (optionally filter by name)

Options:
  --format <format>  Output text or a versioned JSON report
  --json      Output as JSON
  -h, --help  display help for command
`,
	"lint": `Usage: contractual lint [options]

Lint all configured contracts

Options:
  -c, --contract <name>  Lint specific contract
  --format <format>      Output format: text, json (default: "text")
  --fail-on-warn         Exit 1 on warnings
  -h, --help             display help for command
`,
	"diff": `Usage: contractual diff [options]

Show all changes between current specs and last versioned snapshots

Options:
  -c, --contract <name>  Diff specific contract
  --format <format>      Output format: text, json (default: "text")
  --severity <level>     Filter: all, breaking, non-breaking, patch (default:
                         "all")
  --verbose              Show JSON Pointer paths for each change
  -h, --help             display help for command
`,
	"breaking": `Usage: contractual breaking [options]

Detect breaking changes against last snapshot

Options:
  -c, --contract <name>  Check specific contract
  --format <format>      Output format: text, json (default: "text")
  --fail-on <level>      Exit 1 on: breaking, non-breaking, any (default:
                         "breaking")
  -h, --help             display help for command
`,
	"changeset": `Usage: contractual changeset [options]

Create changeset from detected changes

Commands:
  add    Record one requested version bump
  plan   Preview changes and validate coverage
  apply  Write the proposed versions, changelogs and release record

Options:
  -h, --help  display help for command
`,
	"version": `Usage: contractual version [options]

Consume changesets and bump versions

Options:
  -y, --yes          Skip confirmation prompt
  --dry-run          Preview without applying
  --json             Output JSON (implies --yes)
  --no-sync-version  Skip updating version field inside spec files
  -h, --help         display help for command
`,
	"pre": `Usage: contractual pre [options] [command]

Manage pre-release versions

Options:
  -h, --help      display help for command

Commands:
  enter <tag>     Enter pre-release mode (e.g., alpha, beta, rc)
  exit            Exit pre-release mode
  status          Show pre-release status
  help [command]  display help for command
`,
	"pre enter": `Usage: contractual pre enter [options] <tag>

Enter pre-release mode (e.g., alpha, beta, rc)

Options:
  -h, --help  display help for command
`,
	"pre exit": `Usage: contractual pre exit [options]

Exit pre-release mode

Options:
  -h, --help  display help for command
`,
	"pre status": `Usage: contractual pre status [options]

Show pre-release status

Options:
  --format <format>  text or json
  -h, --help  display help for command
`,
	"package": `Usage: contractual package <action> <name> [options]

Commands:
  init    Add a dedicated npm manifest
  export  Write a preview of the working files
  -h, --help  display help for command
`,
	"release": `Usage: contractual release <action> [release-id] [options]

Commands:
  list     Show approved releases on the release branch
  inspect  Read one immutable approval
  plan     Inspect outstanding deliveries
  publish  Reconcile approved contracts with their registry
  verify   Check a transferred archive against an approval
  -h, --help  display help for command
`,
	"registry": `Usage: contractual registry [command]

Commands:
  diff               Compare two exact contract versions
  inspect            Inspect an npm contract without installing it
  list               Report npm inventory coverage
  -h, --help         display help for command
`,
	"registry diff": `Usage: contractual registry diff @scope/package --from <version> --to <version>

Compare two exact versions without a producer checkout

Options:
  --format <format>  Output format: text or json (default: "text")
  -h, --help         display help for command
`,
	"registry inspect": `Usage: contractual registry inspect @scope/package@<version-or-range>

Read a contract using npm's configured registry and user credentials

Options:
  --locked           Read @scope/package from package-lock.json instead
  --format <format>  Output format: text or json (default: "text")
  -h, --help         display help for command
`,
	"registry list": `Usage: contractual registry list [options]

Report inventory coverage. Generic npm does not expose a complete catalog.

Options:
  --format <format>  Output format: text or json (default: "text")
  -h, --help         display help for command
`,
	"status": `Usage: contractual status [options]

Show current versions and pending changesets

Options:
  -h, --help  display help for command
`,
}
