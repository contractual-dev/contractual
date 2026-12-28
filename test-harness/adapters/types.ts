// Type-only wire contracts for the native test adapters, adapted from the legacy
// TypeScript declarations. See NOTICE for license information.

export type ChangeSeverity = 'breaking' | 'non-breaking' | 'patch' | 'unknown';

export interface Change {
  path: string;
  severity: ChangeSeverity;
  category: string;
  message: string;
  oldValue?: unknown;
  newValue?: unknown;
}

export interface DiffSummary {
  breaking: number;
  nonBreaking: number;
  patch: number;
  unknown: number;
}

export type SuggestedBump = 'major' | 'minor' | 'patch' | 'none';

export interface DiffResult {
  contract: string;
  changes: Change[];
  summary: DiffSummary;
  suggestedBump: SuggestedBump;
}

export type LintSeverity = 'error' | 'warning';

export interface LintIssue {
  path: string;
  message: string;
  rule?: string;
  severity: LintSeverity;
}

export interface LintResult {
  contract: string;
  specPath: string;
  errors: LintIssue[];
  warnings: LintIssue[];
}

export interface LintOptions {
  ruleset?: string;
  [key: string]: unknown;
}

export type ChangeType =
  | 'property-added'
  | 'property-removed'
  | 'required-added'
  | 'required-removed'
  | 'type-changed'
  | 'type-narrowed'
  | 'type-widened'
  | 'enum-value-added'
  | 'enum-value-removed'
  | 'enum-added'
  | 'enum-removed'
  | 'constraint-tightened'
  | 'constraint-loosened'
  | 'format-changed'
  | 'format-added'
  | 'format-removed'
  | 'additional-properties-denied'
  | 'additional-properties-allowed'
  | 'additional-properties-changed'
  | 'property-names-changed'
  | 'dependent-required-added'
  | 'dependent-required-removed'
  | 'dependent-schemas-changed'
  | 'unevaluated-properties-changed'
  | 'items-changed'
  | 'min-items-increased'
  | 'max-items-decreased'
  | 'min-contains-changed'
  | 'max-contains-changed'
  | 'unevaluated-items-changed'
  | 'ref-target-changed'
  | 'description-changed'
  | 'title-changed'
  | 'default-changed'
  | 'examples-changed'
  | 'deprecated-changed'
  | 'read-only-changed'
  | 'write-only-changed'
  | 'content-encoding-changed'
  | 'content-media-type-changed'
  | 'content-schema-changed'
  | 'anyof-option-added'
  | 'anyof-option-removed'
  | 'oneof-option-added'
  | 'oneof-option-removed'
  | 'allof-member-added'
  | 'allof-member-removed'
  | 'not-schema-changed'
  | 'if-then-else-changed'
  | 'composition-changed'
  | 'path-added'
  | 'path-removed'
  | 'operation-added'
  | 'operation-removed'
  | 'parameter-added'
  | 'parameter-required-added'
  | 'parameter-removed'
  | 'parameter-required-changed'
  | 'parameter-schema-changed'
  | 'request-body-added'
  | 'request-body-removed'
  | 'request-body-required-added'
  | 'request-body-required-removed'
  | 'media-type-added'
  | 'media-type-removed'
  | 'media-schema-added'
  | 'media-schema-removed'
  | 'media-schema-changed'
  | 'response-added'
  | 'response-removed'
  | 'response-schema-changed'
  | 'security-changed'
  | 'server-changed'
  | 'unknown-change';

export type SchemaDirection = 'input' | 'output';

export interface RawChange {
  path: string;
  type: ChangeType;
  oldValue?: unknown;
  newValue?: unknown;
  schemaDirection?: SchemaDirection;
  enumConstraintEquivalent?: boolean;
  propertyAddition?: {
    name: string;
    oldParent: Record<string, unknown>;
    newParent: Record<string, unknown>;
    uncertain?: boolean;
    disjointOneOf?: boolean;
    schemaDialects?: unknown[];
  };
}

export type ContractType = 'openapi' | 'json-schema' | 'asyncapi' | 'odcs';

export interface ContractDefinition {
  name: string;
  type: ContractType;
  path: string;
  lint?: string | false;
  breaking?: string | false;
  syncVersion?: boolean;
  generate?: string[];
}

export interface ChangesetConfig {
  autoDetect?: boolean;
  requireOnPR?: boolean;
}

export type AIProvider = 'anthropic';

export interface AIFeatures {
  explain?: boolean;
  changelog?: boolean;
  enhance?: boolean;
}

export interface AIConfig {
  provider?: AIProvider;
  model?: string;
  features?: AIFeatures;
}

export type VersioningMode = 'independent' | 'fixed';

export interface VersioningConfig {
  mode: VersioningMode;
}

export interface ContractualConfig {
  contracts: ContractDefinition[];
  versioning?: VersioningConfig;
  changeset?: ChangesetConfig;
  ai?: AIConfig;
}

export interface ResolvedContract extends ContractDefinition {
  absolutePath: string;
}

export type StrandsCompatibility = 'incompatible' | 'compatible' | 'unknown';

export type StrandsVersion = 'equal' | 'patch' | 'minor' | 'major' | null;

export interface StrandsTrace {
  readonly compatibility: StrandsCompatibility;
  readonly left: string | null;
  readonly right: string | null;
}

export interface SemanticVersion {
  readonly major: number;
  readonly minor: number;
  readonly patch: number;
  readonly version: string;
}

export interface CompareResult {
  readonly version: StrandsVersion;
  readonly traces: StrandsTrace[];
  readonly newVersion: SemanticVersion | null;
  readonly message?: string;
}

export interface CompareOptions {
  readonly currentVersion?: string;
  readonly draft?: JsonSchemaDraft;
}

export type JsonSchemaDraft = 'draft-07' | 'draft-2019-09' | 'draft-2020-12';
