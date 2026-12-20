# Shared native types

Import `github.com/contractual-dev/contractual/native/packages/types`. The package
ports the exports of the TypeScript `packages/types` package and has no external
dependencies. DTOs use the existing camelCase JSON keys.

- String enums preserve their TypeScript values. Common constants include
  `ContractTypeOpenAPI`, `SeverityBreaking`, `ChangeTypePropertyAdded`,
  `SchemaDirectionInput`, `SuggestedBumpMajor`, `LintSeverityError` and
  `BumpMajor`. `ContractTypes` lists the supported formats and
  `ChangeTypeSeverity` contains all 67 default classifications. Treat both
  collections as read-only. The four `Is…` guards accept raw strings or typed
  members of their respective enum. `IsChangeType` checks only the declared
  categories. The TypeScript `in` guard also accepts inherited object keys such
  as `constructor` and `toString`, which are outside the change type enum.
- Use `Optional[T]` on wire fields corresponding to TypeScript optional
  properties. Its zero value is omitted from JSON. Construct a present value
  with `Some(value)` and an explicit null with `Null[T]()`. `IsSet()` includes
  null, `IsNull()` identifies null, and `Get()` returns `(value, true)` for
  non-null values. `Or(default)` is convenient for config defaults.
- `Array[T]` and `Object[T]` are regular slices and string-keyed maps for required
  JSON arrays and records. Their zero values marshal as `[]` and `{}`.
  Explicit null for these required collections is invalid. Wrap them in
  `Optional` where the corresponding property can be omitted or null.
- The string-or-false linter and differ overrides use `ToolOverride`. Construct
  strings with `StringOverride(command)` and false with `DisabledOverride()`.
  `Command()` returns a string and a boolean identifying a string override.
  `Disabled()` identifies false. `ContractDefinition.Lint` and `.Breaking` wrap
  this type in `Optional` so they can also represent omission and null.
- `Change.OldValue`, `Change.NewValue` and their `RawChange` equivalents use
  `Optional[any]` to distinguish absent schema values from null. Use
  `Some[any](value)` for present values and `Null[any]()` for null. JSON decoding
  preserves nested numbers as `json.Number`, including large integers.
  Values may contain maps, arrays, booleans, strings, numbers or nil. Native
  differs must account for the TypeScript runtime’s JavaScript Number semantics
  when comparing numeric values (for example, `1` and `1.0` are equal in JS).
- `LintOptions` and `DiffOptions` are extensible `Object[any]` maps. The known
  keys are `ruleset` (string) and `includeMetadata` (boolean), respectively.
  A missing map key is an omitted option and a nil map value is null. Other
  keys are supported for tool-specific options.
- `LintFn` and `DiffFn` take spec paths and an options map, and return a result
  and an error. Pass nil options for defaults. Go callers can invoke these
  functions synchronously or in goroutines.
- `RawChange.PropertyAddition` uses the named `PropertyAddition` DTO. The
  values in `StatusCommandResult.PendingBumps` use `PendingBump`.
- JSON Pointer paths and ISO 8601 timestamps remain strings to preserve their
  original spelling, including the empty root pointer and timestamp offsets
  or fractional precision. Validation and path construction belong to callers.
  JSON object member order is unspecified.
- For JSON output matching JavaScript HTML character escaping, configure the
  outer `json.Encoder` with `SetEscapeHTML(false)`. The wire types preserve
  that setting. Go still emits Unicode escapes for U+2028 and U+2029 in typed
  strings, which decode back to the original characters.
- `SimpleVersionEntry.Released` is optional because older aggregate versions
  files contain entries with no release timestamp. The versions store should
  preserve unknown keys and member order in unaffected persisted entries when
  rewriting a versions file. The typed map alone cannot preserve that metadata.

Example of constructing a raw removal that had an explicit null value:

```go
change := types.RawChange{
    Path:     "/properties/nullable~1field",
    Type:     types.ChangeTypePropertyRemoved,
    OldValue: types.Null[any](),
}
```

Example of disabling linting and version synchronization for a contract:

```go
contract := types.ContractDefinition{
    Name:        "orders",
    Type:        types.ContractTypeOpenAPI,
    Path:        "orders.yaml",
    Lint:        types.Some(types.DisabledOverride()),
    SyncVersion: types.Some(false),
}
```

These are wire DTOs. Configuration resolution, schema validation, timestamp
creation, severity overrides and version calculations belong to their consuming
packages.
