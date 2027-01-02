// SPDX-License-Identifier: Apache-2.0

package types

// ChangeSeverity classifies a detected change by its compatibility impact.
type ChangeSeverity string

const (
	SeverityBreaking    ChangeSeverity = "breaking"
	SeverityNonBreaking ChangeSeverity = "non-breaking"
	SeverityPatch       ChangeSeverity = "patch"
	SeverityUnknown     ChangeSeverity = "unknown"
)

// IsChangeSeverity checks whether a string or ChangeSeverity is valid.
func IsChangeSeverity(value any) bool {
	severity, ok := enumValue[ChangeSeverity](value)
	if !ok {
		return false
	}
	switch severity {
	case SeverityBreaking, SeverityNonBreaking, SeverityPatch, SeverityUnknown:
		return true
	default:
		return false
	}
}

// Change describes a classified change. Path is a JSON Pointer. OldValue and
// NewValue distinguish an absent value from any JSON value, including null.
type Change struct {
	Path     string         `json:"path"`
	Severity ChangeSeverity `json:"severity"`
	Category string         `json:"category"`
	Message  string         `json:"message"`
	OldValue Optional[any]  `json:"oldValue,omitzero"`
	NewValue Optional[any]  `json:"newValue,omitzero"`
}

// DiffSummary contains change counts by severity.
type DiffSummary struct {
	Breaking    int `json:"breaking"`
	NonBreaking int `json:"nonBreaking"`
	Patch       int `json:"patch"`
	Unknown     int `json:"unknown"`
}

// SuggestedBump is a recommended semver increment, including no increment.
type SuggestedBump string

const (
	SuggestedBumpMajor SuggestedBump = "major"
	SuggestedBumpMinor SuggestedBump = "minor"
	SuggestedBumpPatch SuggestedBump = "patch"
	SuggestedBumpNone  SuggestedBump = "none"
)

// DiffResult is the result of comparing two spec versions.
type DiffResult struct {
	Contract      string        `json:"contract"`
	Changes       Array[Change] `json:"changes"`
	Summary       DiffSummary   `json:"summary"`
	SuggestedBump SuggestedBump `json:"suggestedBump"`
}

// LintSeverity is the severity of a linter diagnostic.
type LintSeverity string

const (
	LintSeverityError   LintSeverity = "error"
	LintSeverityWarning LintSeverity = "warning"
)

// LintIssue is a diagnostic at a JSON Pointer or line:column location.
type LintIssue struct {
	// Source overrides the entrypoint for a workspace diagnostic in a referenced file.
	Source   string           `json:"-"`
	Path     string           `json:"path"`
	Message  string           `json:"message"`
	Rule     Optional[string] `json:"rule,omitzero"`
	Severity LintSeverity     `json:"severity"`
}

// LintResult contains the diagnostics for a spec file.
type LintResult struct {
	Contract string           `json:"contract"`
	SpecPath string           `json:"specPath"`
	Errors   Array[LintIssue] `json:"errors"`
	Warnings Array[LintIssue] `json:"warnings"`
}

// LintOptions accepts a ruleset string ("ruleset") and arbitrary tool options.
// A missing map key represents an omitted option; a nil value represents null.
type LintOptions = Object[any]

// LintFn is the signature of a native linter. Use nil options for defaults.
type LintFn func(specPath string, options LintOptions) (LintResult, error)

// DiffOptions accepts an includeMetadata boolean and arbitrary tool options.
type DiffOptions = Object[any]

// DiffFn is the signature of a native differ. Use nil options for defaults.
type DiffFn func(oldSpecPath, newSpecPath string, options DiffOptions) (DiffResult, error)

// ChangeType is a structural change category before severity classification.
type ChangeType string

const (
	// Property-level changes
	ChangeTypePropertyAdded   ChangeType = "property-added"
	ChangeTypePropertyRemoved ChangeType = "property-removed"
	ChangeTypeRequiredAdded   ChangeType = "required-added"
	ChangeTypeRequiredRemoved ChangeType = "required-removed"
	// Type-level changes
	ChangeTypeTypeChanged  ChangeType = "type-changed"
	ChangeTypeTypeNarrowed ChangeType = "type-narrowed"
	ChangeTypeTypeWidened  ChangeType = "type-widened"
	// Enum-level changes
	ChangeTypeEnumValueAdded   ChangeType = "enum-value-added"
	ChangeTypeEnumValueRemoved ChangeType = "enum-value-removed"
	ChangeTypeEnumAdded        ChangeType = "enum-added"
	ChangeTypeEnumRemoved      ChangeType = "enum-removed"
	// Constraint-level changes
	ChangeTypeConstraintTightened ChangeType = "constraint-tightened"
	ChangeTypeConstraintLoosened  ChangeType = "constraint-loosened"
	ChangeTypeFormatChanged       ChangeType = "format-changed"
	ChangeTypeFormatAdded         ChangeType = "format-added"
	ChangeTypeFormatRemoved       ChangeType = "format-removed"
	// Object-level changes
	ChangeTypeAdditionalPropertiesDenied   ChangeType = "additional-properties-denied"
	ChangeTypeAdditionalPropertiesAllowed  ChangeType = "additional-properties-allowed"
	ChangeTypeAdditionalPropertiesChanged  ChangeType = "additional-properties-changed"
	ChangeTypePropertyNamesChanged         ChangeType = "property-names-changed"
	ChangeTypeDependentRequiredAdded       ChangeType = "dependent-required-added"
	ChangeTypeDependentRequiredRemoved     ChangeType = "dependent-required-removed"
	ChangeTypeDependentSchemasChanged      ChangeType = "dependent-schemas-changed"
	ChangeTypeUnevaluatedPropertiesChanged ChangeType = "unevaluated-properties-changed"
	// Array-level changes
	ChangeTypeItemsChanged            ChangeType = "items-changed"
	ChangeTypeMinItemsIncreased       ChangeType = "min-items-increased"
	ChangeTypeMaxItemsDecreased       ChangeType = "max-items-decreased"
	ChangeTypeMinContainsChanged      ChangeType = "min-contains-changed"
	ChangeTypeMaxContainsChanged      ChangeType = "max-contains-changed"
	ChangeTypeUnevaluatedItemsChanged ChangeType = "unevaluated-items-changed"
	// Ref-level changes
	ChangeTypeRefTargetChanged ChangeType = "ref-target-changed"
	// Metadata-level changes (patch)
	ChangeTypeDescriptionChanged ChangeType = "description-changed"
	ChangeTypeTitleChanged       ChangeType = "title-changed"
	ChangeTypeDefaultChanged     ChangeType = "default-changed"
	ChangeTypeExamplesChanged    ChangeType = "examples-changed"
	// Annotation changes (patch per Strands API)
	ChangeTypeDeprecatedChanged ChangeType = "deprecated-changed"
	ChangeTypeReadOnlyChanged   ChangeType = "read-only-changed"
	ChangeTypeWriteOnlyChanged  ChangeType = "write-only-changed"
	// Content keyword changes (patch per Strands API)
	ChangeTypeContentEncodingChanged  ChangeType = "content-encoding-changed"
	ChangeTypeContentMediaTypeChanged ChangeType = "content-media-type-changed"
	ChangeTypeContentSchemaChanged    ChangeType = "content-schema-changed"
	// Granular composition changes (replacing generic composition-changed)
	ChangeTypeAnyOfOptionAdded   ChangeType = "anyof-option-added"
	ChangeTypeAnyOfOptionRemoved ChangeType = "anyof-option-removed"
	ChangeTypeOneOfOptionAdded   ChangeType = "oneof-option-added"
	ChangeTypeOneOfOptionRemoved ChangeType = "oneof-option-removed"
	ChangeTypeAllOfMemberAdded   ChangeType = "allof-member-added"
	ChangeTypeAllOfMemberRemoved ChangeType = "allof-member-removed"
	ChangeTypeNotSchemaChanged   ChangeType = "not-schema-changed"
	ChangeTypeIfThenElseChanged  ChangeType = "if-then-else-changed"
	// Legacy composition (for backward compat)
	ChangeTypeCompositionChanged ChangeType = "composition-changed"
	// OpenAPI structural changes
	ChangeTypePathAdded                  ChangeType = "path-added"
	ChangeTypePathRemoved                ChangeType = "path-removed"
	ChangeTypeOperationAdded             ChangeType = "operation-added"
	ChangeTypeOperationRemoved           ChangeType = "operation-removed"
	ChangeTypeParameterAdded             ChangeType = "parameter-added"
	ChangeTypeParameterRequiredAdded     ChangeType = "parameter-required-added"
	ChangeTypeParameterRemoved           ChangeType = "parameter-removed"
	ChangeTypeParameterRequiredChanged   ChangeType = "parameter-required-changed"
	ChangeTypeParameterSchemaChanged     ChangeType = "parameter-schema-changed"
	ChangeTypeRequestBodyAdded           ChangeType = "request-body-added"
	ChangeTypeRequestBodyRemoved         ChangeType = "request-body-removed"
	ChangeTypeRequestBodyRequiredAdded   ChangeType = "request-body-required-added"
	ChangeTypeRequestBodyRequiredRemoved ChangeType = "request-body-required-removed"
	ChangeTypeMediaTypeAdded             ChangeType = "media-type-added"
	ChangeTypeMediaTypeRemoved           ChangeType = "media-type-removed"
	ChangeTypeMediaSchemaAdded           ChangeType = "media-schema-added"
	ChangeTypeMediaSchemaRemoved         ChangeType = "media-schema-removed"
	ChangeTypeMediaSchemaChanged         ChangeType = "media-schema-changed"
	ChangeTypeResponseAdded              ChangeType = "response-added"
	ChangeTypeResponseRemoved            ChangeType = "response-removed"
	ChangeTypeResponseSchemaChanged      ChangeType = "response-schema-changed"
	ChangeTypeSecurityChanged            ChangeType = "security-changed"
	ChangeTypeServerChanged              ChangeType = "server-changed"
	// Catch-all for unrecognized changes
	ChangeTypeUnknownChange ChangeType = "unknown-change"
)

// ChangeTypeSeverity maps every structural change type to its default
// severity. Context-aware differs may refine this classification; treat the
// exported table as read-only.
var ChangeTypeSeverity = map[ChangeType]ChangeSeverity{
	// Breaking changes (major)
	ChangeTypePropertyRemoved:            SeverityBreaking,
	ChangeTypeRequiredAdded:              SeverityBreaking,
	ChangeTypeTypeChanged:                SeverityBreaking,
	ChangeTypeTypeNarrowed:               SeverityBreaking,
	ChangeTypeEnumValueRemoved:           SeverityBreaking,
	ChangeTypeEnumAdded:                  SeverityBreaking,
	ChangeTypeConstraintTightened:        SeverityBreaking,
	ChangeTypeAdditionalPropertiesDenied: SeverityBreaking,
	ChangeTypeItemsChanged:               SeverityBreaking,
	ChangeTypeMinItemsIncreased:          SeverityBreaking,
	ChangeTypeMaxItemsDecreased:          SeverityBreaking,
	ChangeTypeRefTargetChanged:           SeverityBreaking,
	ChangeTypeDependentRequiredAdded:     SeverityBreaking,
	// Composition breaking changes (per Strands API)
	ChangeTypeAnyOfOptionAdded: SeverityBreaking,
	ChangeTypeOneOfOptionAdded: SeverityBreaking,
	ChangeTypeAllOfMemberAdded: SeverityBreaking,
	ChangeTypeNotSchemaChanged: SeverityBreaking,
	// Non-breaking changes (minor)
	ChangeTypePropertyAdded:               SeverityNonBreaking,
	ChangeTypeRequiredRemoved:             SeverityNonBreaking,
	ChangeTypeTypeWidened:                 SeverityNonBreaking,
	ChangeTypeEnumValueAdded:              SeverityNonBreaking,
	ChangeTypeEnumRemoved:                 SeverityNonBreaking,
	ChangeTypeConstraintLoosened:          SeverityNonBreaking,
	ChangeTypeAdditionalPropertiesAllowed: SeverityNonBreaking,
	ChangeTypeAdditionalPropertiesChanged: SeverityNonBreaking,
	ChangeTypeDependentRequiredRemoved:    SeverityNonBreaking,
	// Composition non-breaking changes (per Strands API)
	ChangeTypeAnyOfOptionRemoved: SeverityNonBreaking,
	ChangeTypeOneOfOptionRemoved: SeverityNonBreaking,
	ChangeTypeAllOfMemberRemoved: SeverityNonBreaking,
	// Patch-level changes (per Strands API - format is annotation)
	ChangeTypeFormatAdded:        SeverityPatch,
	ChangeTypeFormatRemoved:      SeverityPatch,
	ChangeTypeFormatChanged:      SeverityPatch,
	ChangeTypeDescriptionChanged: SeverityPatch,
	ChangeTypeTitleChanged:       SeverityPatch,
	ChangeTypeDefaultChanged:     SeverityPatch,
	ChangeTypeExamplesChanged:    SeverityPatch,
	// Annotation changes (patch per Strands API)
	ChangeTypeDeprecatedChanged: SeverityPatch,
	ChangeTypeReadOnlyChanged:   SeverityPatch,
	ChangeTypeWriteOnlyChanged:  SeverityPatch,
	// Content keyword changes (patch per Strands API)
	ChangeTypeContentEncodingChanged:  SeverityPatch,
	ChangeTypeContentMediaTypeChanged: SeverityPatch,
	ChangeTypeContentSchemaChanged:    SeverityPatch,
	// Requires manual review (unknown)
	ChangeTypePropertyNamesChanged:         SeverityUnknown,
	ChangeTypeDependentSchemasChanged:      SeverityUnknown,
	ChangeTypeUnevaluatedPropertiesChanged: SeverityUnknown,
	ChangeTypeUnevaluatedItemsChanged:      SeverityUnknown,
	ChangeTypeMinContainsChanged:           SeverityUnknown,
	ChangeTypeMaxContainsChanged:           SeverityUnknown,
	ChangeTypeIfThenElseChanged:            SeverityUnknown,
	ChangeTypeCompositionChanged:           SeverityUnknown,
	// OpenAPI structural changes
	ChangeTypePathRemoved:                SeverityBreaking,
	ChangeTypeOperationRemoved:           SeverityBreaking,
	ChangeTypeParameterAdded:             SeverityNonBreaking,
	ChangeTypeParameterRequiredAdded:     SeverityBreaking,
	ChangeTypeParameterRemoved:           SeverityBreaking,
	ChangeTypeParameterRequiredChanged:   SeverityBreaking,
	ChangeTypeRequestBodyRemoved:         SeverityBreaking,
	ChangeTypeResponseRemoved:            SeverityBreaking,
	ChangeTypeSecurityChanged:            SeverityBreaking,
	ChangeTypePathAdded:                  SeverityNonBreaking,
	ChangeTypeOperationAdded:             SeverityNonBreaking,
	ChangeTypeRequestBodyAdded:           SeverityNonBreaking,
	ChangeTypeRequestBodyRequiredAdded:   SeverityBreaking,
	ChangeTypeRequestBodyRequiredRemoved: SeverityNonBreaking,
	ChangeTypeMediaTypeAdded:             SeverityNonBreaking,
	ChangeTypeMediaTypeRemoved:           SeverityBreaking,
	ChangeTypeMediaSchemaAdded:           SeverityUnknown,
	ChangeTypeMediaSchemaRemoved:         SeverityUnknown,
	ChangeTypeMediaSchemaChanged:         SeverityUnknown,
	ChangeTypeResponseAdded:              SeverityNonBreaking,
	ChangeTypeServerChanged:              SeverityNonBreaking,
	ChangeTypeParameterSchemaChanged:     SeverityUnknown,
	ChangeTypeResponseSchemaChanged:      SeverityUnknown,
	ChangeTypeUnknownChange:              SeverityUnknown,
}

// IsChangeType checks whether a string or ChangeType has a default severity.
func IsChangeType(value any) bool {
	changeType, ok := enumValue[ChangeType](value)
	if !ok {
		return false
	}
	_, ok = ChangeTypeSeverity[changeType]
	return ok
}

// SchemaDirection is the consumer-relative direction of a surrounding schema.
type SchemaDirection string

const (
	SchemaDirectionInput  SchemaDirection = "input"
	SchemaDirectionOutput SchemaDirection = "output"
)

// PropertyAddition is the schema context for a newly declared property.
type PropertyAddition struct {
	Name           string               `json:"name"`
	OldParent      Object[any]          `json:"oldParent"`
	NewParent      Object[any]          `json:"newParent"`
	Uncertain      Optional[bool]       `json:"uncertain,omitzero"`
	DisjointOneOf  Optional[bool]       `json:"disjointOneOf,omitzero"`
	SchemaDialects Optional[Array[any]] `json:"schemaDialects,omitzero"`
}

// RawChange is an unclassified structural change at a JSON Pointer path.
type RawChange struct {
	Path                     string                     `json:"path"`
	Type                     ChangeType                 `json:"type"`
	OldValue                 Optional[any]              `json:"oldValue,omitzero"`
	NewValue                 Optional[any]              `json:"newValue,omitzero"`
	SchemaDirection          Optional[SchemaDirection]  `json:"schemaDirection,omitzero"`
	EnumConstraintEquivalent Optional[bool]             `json:"enumConstraintEquivalent,omitzero"`
	PropertyAddition         Optional[PropertyAddition] `json:"propertyAddition,omitzero"`
	InCappedContains         bool                       `json:"-"`
}
