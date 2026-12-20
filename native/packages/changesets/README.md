# Native changesets and versioning

Import `github.com/contractual-dev/contractual/native/packages/changesets`.
The package ports the MIT-licensed TypeScript changesets package using the
shared native `types` DTOs. See the native license and notice.

- `CreateChangeset`, `GenerateChangesetName`, `GenerateUniqueChangesetName`,
  `ParseChangeset`, `ReadChangesets`, `AggregateBumps` and
  `ExtractContractChanges` cover changeset creation and consumption.
  `ReadChangesetsDetailed` returns each typed file with its authored contract
  order. `ReadChangesetsWithOrder` also returns the first-seen contract order
  across all files for callers iterating aggregated bumps.
- `NewVersionManager(dir)` loads the aggregate registry. `GetVersion` and
  `GetSnapshotPath` return a string and presence flag. `GetAllVersions` returns
  a copy of the current versions. `ContractNames` returns their persisted order.
  `SetVersion` and `Bump` write the snapshot and registry; both return errors.
  Registry entries require string version and release timestamp fields.
  Bumps and sets replace the updated entry with these two fields while
  retaining the order and unknown fields of all other entries. In-process
  registry mutations reload before applying changes.
- `NewPreReleaseManager(dir)` manages `pre.json`. `GetState` returns a pointer
  (nil if absent or unreadable) and `GetTag` returns a string and presence flag.
- `IncrementVersion` and `IncrementVersionWithPreRelease` implement npm-semver
  validation, release promotion and prerelease identifier behavior.
- `UpdateSpecVersion(path, version, contractType, warn...)` synchronizes
  OpenAPI, AsyncAPI and ODCS versions. The optional `func(string)` receives
  YAML recovery warnings; the default prints them to stderr. The returned
  bool denotes a supported version field, including a skipped malformed YAML
  sync. The returned error reports read/write and unrecoverable clean spec
  failures. JSON Schema is a no-op.
- `AppendChangelog` prepends entries and `FormatDate` formats a local date.

The clean YAML writer matches the legacy bytes for the original OpenAPI fixtures
and the dependency spike's YAML cases. For malformed documents, it edits only
an identified scalar, preserving the other bytes, or skips the write and emits
a warning. The compatibility formatting and syntax-error mappings cover the
tested legacy behaviors. Arbitrary YAML layout or parser diagnostics outside
those cases may differ.

The Go tests hash exact legacy output for all 18 original OpenAPI fixtures,
port the malformed YAML unit test, and exercise changeset parsing, file
creation, registry preservation, prerelease state, semver and changelog bytes.
The native package uses the pinned pure-Go Masterminds semver and yaml.v3
dependencies, with compatibility logic at their boundaries.
