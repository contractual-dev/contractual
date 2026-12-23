@regression @cli
Feature: Keep project settings intact during routine checks

  Background:
    Given the project has an empty .contractual/versions.json object

  @R13C-01
  Scenario: The team starts with just a list of contracts
    Given contractual.yaml only lists the OpenAPI contract api at specs/api.yaml with lint disabled
    When I run "contractual lint"
    Then the command succeeds
    And the only contract in contractual.yaml is still named "api" with type "openapi"

  @R13C-02
  Scenario: Contributors can ask for automatic detection without requiring a changeset on every pull request
    Given the API has lint disabled and changesets use automatic detection with no pull request requirement
    When I run "contractual lint"
    Then the command succeeds
    And contractual.yaml keeps changeset.autoDetect true and changeset.requireOnPR false

  @R13C-27
  Scenario: Require a changeset on pull requests without configuring AI
    Given the API has lint disabled and no AI settings
    And changesets are required on pull requests with automatic detection off
    When I run "contractual lint"
    Then the command succeeds
    And contractual.yaml keeps changeset.autoDetect false and changeset.requireOnPR true
    And contractual.yaml still has no ai section

  @R13C-28
  Scenario: The team opts into explanations without setting a changeset policy
    Given the API has lint disabled and Anthropic explanations enabled with no changeset settings
    When I run "contractual lint"
    Then the command succeeds
    And contractual.yaml keeps "anthropic" as the provider with explanations enabled
    And contractual.yaml still has no changeset section

  @R13C-03
  Scenario: A team can keep its chosen model while turning off all AI features
    Given the API has lint disabled and the team selected Anthropic claude-3-sonnet with every AI feature off
    When I run "contractual lint"
    Then the command succeeds
    And contractual.yaml keeps provider "anthropic" and model "claude-3-sonnet"
    And explain, changelog and enhance all remain false

  @R13C-04
  Scenario: A shared file pattern covers the Order schema
    Given all-schemas uses "schemas/*.json" with lint disabled and the Order schema is in schemas/order.json
    When I run "contractual lint"
    Then the command succeeds
    And "schemas/order.json" still exists

  @R13C-26
  Scenario: The API definition lives in a versioned source directory
    Given nested-api uses "src/contracts/api/v1/openapi.yaml" with lint disabled
    When I run "contractual lint"
    Then the command succeeds
    And "src/contracts/api/v1/openapi.yaml" still exists

  @R13C-24
  Scenario: Looking up status preserves the tools chosen for the API
    Given full-contract uses Spectral, oasdiff and a TypeScript Axios client generator for specs/api.yaml
    When I run "contractual status"
    Then the command succeeds
    And the first contract still sets lint to "spectral" and breaking to "oasdiff"
    And its only generation command is "openapi-generator generate -i specs/api.yaml -g typescript-axios -o ./client"

  @R13C-25
  Scenario: The API and event schema follow different review policies
    Given the API uses Spectral while the events JSON Schema opts out of lint and compatibility checks
    And changesets are required on pull requests with automatic detection on
    And Anthropic explanations are enabled with changelogs off
    When I run "contractual status"
    Then the command succeeds
    And contractual.yaml still lists two contracts with Spectral on the first and both checks disabled on the second
    And automatic detection and AI explanations both remain enabled
