# In-memory beta acceptance

Run `go test ./internal/...` for the available workspace, schema and versioning checks.
Run `go test ./internal/workspace -run 'TestVersionDrift|TestPlanSync|TestInvalidManagedFields'`
to isolate version inspection and read-only sync planning. A dedicated npm
manifest must match its contract's version.json. Only an explicit per-contract
`syncVersion: true` also checks OpenAPI info.version. The planner identifies
field edits for the selected contract even when inspection rejects drift.
Applying these edits through the CLI remains a separate step.

Run `go test -tags beta_integration ./internal/...` for the full suite, or replace
`...` with a single package. Missing operations currently fail compilation.
Each test calls the intended operation directly with supplied values. No real
files, Git, processes, registry or GitHub services are needed.

| Source under `acceptance/features/` | Package | Go tests (omit `_test.go`) |
| --- | --- | --- |
| I1 · workspace-discovery.feature | workspace | project, setup, drift, sync, removal_sync |
| I2 · review-coverage.feature | versioning | review_inputs, review_plan |
| I3 · artifact-selection.feature | artifacts | selection, digest |
| I4 · release-decisions.feature | publication | delivery, finalization |
| I5 · registry-classification.feature | registry | comparison_inputs, classification |
| C19 · release-history.feature | releases | identity (synthetic ambiguity only) |

The direct test calls and assertions describe the decisions under review.
The following internal Go shapes are provisional. Reconcile names, result codes
and representations with the implementation as each operation lands, then
remove its test build constraint. These shapes carry no public API commitment.
Review the digest encoding and README wording together with the CLI fixtures.

```go
// workspace
func CheckRemoval(Project, []types.ChangesetFile, string) error

// versioning
type Contract struct {
    Version, Document, Manifest string
    Files map[string]string
}
type Review struct {
    Approved, Base, Head, Proposed map[string]Contract
    Previous, Pending []types.ChangesetFile
    Channel string
    FailOnBreaking, FullHistory bool
}
type Decision struct {
    Prior, Next, Status, Package string
    Minimum types.SuggestedBump
    Requested types.BumpType
    PRBreaking, GateFailed bool
}
func Plan(Review) map[string]Decision
func CheckFirstPublication(string, Contract, Contract, []types.ChangesetFile) string

// artifacts
type Source struct {
    Type, Entrypoint, Manifest string
    Files, Mappings map[string]string
}
type Selection struct {
    Files, Excluded, Resolved map[string]string
    Chain []string
    Problem, Location, Target string
}
type File struct{ Role, Data string }
type Payload struct {
    Name, Version, Type, Entrypoint, Metadata, Workspace, Commit, ReleaseID string
    Modified int
    Files map[string]File
}
func Select(Source) Selection
func ReviewedDigest(Payload) (string, error)
func GenerateREADME([]byte) ([]byte, error)

// publication
type Member struct{ Producer, Contract, Package, Version, Digest, Registry string }
type Observation struct {
    Status, RetryAfter int
    Body *Member
    ReadAuthorized, Complete, UploadTimedOut bool
}
type Delivery struct {
    Approved, Proposed Member
    Commit, TagCommit, ReleaseID string
    WriteGranted bool
    Exact Observation
    Attempt, Limit int
    First, DefaultExcludesBeta bool
    BetaEvidenceRegistry, ExplicitBeta string
}
type Work struct {
    Decision, Channel string
    Uploads, Verify []Member
    Delay int
    SwitchIdentity, UpdateLatest bool
}
type Result struct {
    Member Member
    Registry, Audience string
    Archive []byte
    Verified, Private, Restricted, WriteGranted bool
}
type Finalization struct {
    ReleaseID, ReleaseURL, Event string
    GitHubEnabled bool
    Results []Result
}
type Remaining struct {
    Status, Required, ReleaseURL, AudienceNotes string
    Pending, Uploads []Member
    Attachments map[string][]byte
    Warnings []string
    Repack bool
}
func PlanDelivery(Delivery) Work
func Reconcile(Finalization) Remaining

// registry
type Package struct {
    Name, Version, Manifest string
    ReadDenied bool
    Files map[string]string
}
type Classification struct{ Status, Contract, Version, Entrypoint string }
type Page struct {
    Status int
    Next string
    Packages []Package
}
type Filter struct{ Owner, Type, Name string }
type Inventory struct {
    Status, Coverage string
    Names []string
}
type Comparison struct {
    Reason string
    Compatible *bool
}
func Inspect(Package) Classification
func Discover([]Page, Filter) Inventory
func Compare(Package, Package) Comparison

// releases
type Approval struct{ Commit, Words string }
func Resolve([]Approval, string) (Approval, error)
```
