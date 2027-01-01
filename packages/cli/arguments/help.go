// SPDX-License-Identifier: Apache-2.0

package arguments

// Help returns the CLI help text for a registered command path.
func Help(command string) string { return helpText[command] }

const setupHelp = ` [options]

Discover OpenAPI and JSON Schema files and register selected sources in place.
A bare command prompts for names, versions, npm opt-in and a final confirmation.
Use --dry-run --format json without a path to list candidates.

Options:
  -n, --name <name>            Contract name
  -p, --path <path>            Repository-relative source document
  --initial-version <version>  Initial contract version
  --package-name <name>        Opt in to npm with a scoped package name
  --provider <service>         Declare the service providing this contract
  --dry-run                    Preview the plan without writing files
  --format <format>            text or json (noninteractive)
  -y, --yes                    Apply explicit inputs without prompting
  -h, --help                   display help for command

Unattended setup requires --name, --initial-version and --path unless the
source is already in .contractual/contracts/<name>/, where --path is optional.
`

// Keep the current command usage, flag spelling and wrapping stable.
var helpText = map[string]string{
	"changeset apply": `Usage: contractual changeset apply [-y] [--format text|json]

  -h, --help  display help for command
`,
	"changeset plan": `Usage: contractual changeset plan [--format text|json]

Preview pending changesets and prerelease promotions. Only planned contracts
are checked. Other registered contracts may be unchanged. Inspect each with
contractual contract diff <name>. The PR check verifies changeset coverage
for every contract changed in the PR.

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
	"contract lint": `Usage: contractual contract lint [name] [--format text|json] [--fail-on-warn]

  -h, --help  display help for command
`,
	"": `Usage: contractual <group> <action> [target] [options]
       contractual [options] [command]

Schema contract lifecycle orchestrator

Options:
  -V, --version       output the version number
  -h, --help          display help for command

Workspace commands:
  init                      Register existing contracts (also project init)
  project status            Inspect contracts and service references
  contract list             List registered contracts
  contract lint [name]      Validate one contract or all contracts
  contract approved <name>  Write the last approved entrypoint at a Git commit to stdout
  contract diff <name>      Compare a contract with its latest approval
  contract breaking <name>  Fail if the comparison detects breaking changes
  changeset add             Record a requested bump and explanation
  changeset plan            Preview versions for planned contracts
  changeset apply           Write the version proposal
  pre                       Manage prerelease versions
  package                   Prepare a local package or export its files
  release                   Inspect approvals and deliver approved packages
  registry                  Inspect or compare verified npm contracts
  help [command]            Display help for a command

Run contractual <group> --help for options and additional actions.
Legacy snapshot projects can use status, lint, diff, breaking and bare changeset.
The version command remains available for existing automation.
`,
	"init": "Usage: contractual init" + setupHelp,
	"project": `Usage: contractual project [options] [command]

Initialize or inspect the current project

Options:
  -h, --help        display help for command

Commands:
  init [options]    Register the first local contract
  status [options]  Inspect local contracts and service references
  help [command]    display help for command
`,
	"project init": "Usage: contractual project init" + setupHelp,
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
  lint [options] [name]     Validate one contract or all contracts
  sync <name> | --all       Repair managed version fields
  list [options] [name]     List contracts (optionally filter by name)
  help [command]            display help for command
`,
	"contract add": "Usage: contractual contract add" + setupHelp,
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
	"contract approved": `Usage: contractual contract approved <name> --commit <sha>

Write the exact entrypoint bytes from the latest approval of this contract
on the supplied commit's first-parent history. Verify the full payload first.

Options:
  --commit <sha>     Required full trusted Git commit ID (fetch-depth: 0)
  -h, --help         display help for command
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

Legacy snapshot projects only. In a workspace use contractual contract lint [name].

Options:
  -c, --contract <name>  Lint specific contract
  --format <format>      Output format: text, json (default: "text")
  --fail-on-warn         Exit 1 on warnings
  -h, --help             display help for command
`,
	"diff": `Usage: contractual diff [options]

Legacy snapshot projects only. In a workspace use contractual contract diff <name>.

Options:
  -c, --contract <name>  Diff specific contract
  --format <format>      Output format: text, json (default: "text")
  --severity <level>     Filter: all, breaking, non-breaking, patch (default:
                         "all")
  --verbose              Show JSON Pointer paths for each change
  -h, --help             display help for command
`,
	"breaking": `Usage: contractual breaking [options]

Legacy snapshot projects only. In a workspace use contractual contract breaking <name>.

Options:
  -c, --contract <name>  Check specific contract
  --format <format>      Output format: text, json (default: "text")
  --fail-on <level>      Exit 1 on: breaking, non-breaking, any (default:
                         "breaking")
  -h, --help             display help for command
`,
	"changeset": `Usage: contractual changeset <action> [options]

Manage version proposals. Only legacy snapshot projects use bare changeset.

Commands:
  add    Record one requested version bump
  plan   Preview versions for planned contracts
  apply  Write the proposed versions, changelogs and release record

Options:
  -h, --help  display help for command
`,
	"version": `Usage: contractual version [options]

In a workspace use contractual changeset plan to preview changes or
contractual changeset apply to write a version proposal. Legacy projects
consume changesets and bump versions against their snapshots.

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

Legacy snapshot projects only. In a workspace use contractual project status.

Options:
  -h, --help  display help for command
`,
}
