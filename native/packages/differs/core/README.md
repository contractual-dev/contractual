# Native core differ

Import `github.com/contractual-dev/contractual/native/packages/differs/core`.
This package ports the shared schema walker, classifiers, message formatting,
result assembly and in-memory reference resolver from `packages/differs.core`.
It uses the shared `native/packages/types` governance DTOs and has no external
dependencies.

## Ordered input documents

Use `ParseJSON([]byte)` to decode a JSON document as `*Object`, `[]any`,
string, bool, number or nil. Preserve YAML mapping order by constructing
objects through `NewObject(Member{Key: key, Value: value}, ...)` or `Set` in
the order of the source nodes. The ordering is important for exact diagnostic
sequences and for displaying structured enum values.

- `Get(key)` returns the member's value, or `Undefined` if the member is absent.
  `Lookup(key)` returns the value and presence flag. A present nil is JSON null.
- `Has`, `Set`, `Delete` and `Keys` implement member access and mutation.
  `Keys` returns a copy in JavaScript object enumeration order. Canonical
  nonnegative array-index keys below 2^32 - 1 are ordered numerically before
  other keys, which retain their insertion order.
- `AsObject(value)` accepts an ordered object or an ordinary
  `map[string]any` / `types.Object[any]`. Ordinary maps use lexicographic
  UTF-16 order for their non-index keys because their source order is lost.
- `ToMap` copies the immediate object's fields for shared DTOs. Nested
  ordered objects remain ordered. Property-addition context uses this
  representation for `OldParent` and `NewParent`.
- `AsArray` recognizes `[]any`, `types.Array[any]` and `[]string`.
  Use non-nil slices for explicit empty arrays and nil for null.
- `AsNumber` converts standard Go numeric values and `json.Number` to
  binary64. Parsed numbers have JavaScript Number semantics, including
  rounding of large integers, negative-zero equality, and non-finite
  number conversion to null when serialized. `StrictEqual` and `DeepEqual`
  provide the legacy comparison semantics. `StringifyJSON` provides
  JavaScript-style compact display strings for ordered JSON values.
- `AsOptional` and `OptionalValue` convert between the document representation
  and `types.Optional[any]` without conflating omission and explicit null.

Objects are mutable during construction. Treat schemas and the exported
classification/keyword collections as read-only during comparison; callers
may compare the same read-only documents concurrently. Parsed schemas are
JSON trees, with reference cycles represented by strings rather than actual
cycles between Go objects. As with Go's standard JSON decoder, lone UTF-16
surrogates are replaced by U+FFFD. Go objects have own members only, so the
resolver does not traverse JavaScript-inherited prototype properties.

## Comparing schemas

```go
oldSchema, err := core.ParseJSON(oldJSON)
if err != nil {
    return err
}
newSchema, err := core.ParseJSON(newJSON)
if err != nil {
    return err
}

oldResolved := core.ResolveRefs(oldSchema)
newResolved := core.ResolveRefs(newSchema)
raw := core.Walk(oldResolved.Schema, newResolved.Schema)
result := core.AssembleResult(raw, newResolved.Schema, core.AssembleOptions{
    Contract: "orders",
})
```

- `ResolveRefs(schema)` returns a `ResolveResult{Schema, Warnings}`.
  Internal pointers are expanded in enumeration order. Circular references
  are replaced by the original circular reference placeholder; warnings,
  external references, missing references, cached-reference precedence and
  sibling merging follow the legacy implementation. External resources are
  never fetched here. `ExtractRefs`, `HasUnresolvedRefs` and `ValidateRefs`
  expose the corresponding reference analysis operations.
- `Walk(oldSchema, newSchema, basePath...)` returns `[]types.RawChange`.
  Pass resolved schema documents and an optional already-escaped JSON Pointer
  base path. It preserves per-keyword traversal order and the original depth
  limit. `EscapeJSONPointer`, `DecodeJSONPointerSegment` and `JoinPath` can
  be used to construct the paths. Composition and property-addition context
  are included for direction-aware downstream classifiers.
- `Classify(change)`, `ClassifyPropertyAdded(change, schema)` and
  `ClassificationSets` provide legacy categorization. `ClassifyAll`
  evaluates a slice of raw changes with an optional schema and returns a map
  keyed by the addresses of the slice elements, preserving change identity.
- `AssembleResult(raw, resolvedNewSchema, options...)` returns the classified
  `types.DiffResult` including ordered changes, messages, counts and recommended
  bump. Set `AssembleOptions.ClassifyFn` to override severity with schema
  context. `FormatChangeMessage` returns the structural change message,
  including per-segment JSON Pointer decoding.
- The package re-exports the shared governance types and `ChangeTypeSeverity`.
  `NormalizeType`, `ArraysEqual`, the schema guards, and the keyword/direction
  collections correspond to the legacy core utilities.

## Verification

The native tests cover direct-import Strands classification cases from
`tests/e2e/14-strands-conformance.test.ts`, the unchanged order schema
fixtures, ordering, absent/null values, references, composition context,
number equality, formatting and assembly.

The differential run used the previously built TypeScript core at
`9690dd2a5dd8680e692f1999afa134aae40756de`, which is the unchanged
TypeScript source at this branch's base. It compared 203 schema pairs
(121 ordered pairs of existing fixtures, direct-import Strands cases, and
synthetic keyword/ref/composition cases). It checked both resolved schemas
and warning arrays, reference extraction/validation/unresolved flags,
raw changes and assembled results, for 2,030 comparisons. An additional
204 cases checked severity and exact message text for every declared
change type and the unknown fallback. All matched.

Run the native checks from the repository root.

```sh
gofmt -l native/packages/differs/core
go vet ./native/...
go test ./native/...
go test -race ./native/...
```
