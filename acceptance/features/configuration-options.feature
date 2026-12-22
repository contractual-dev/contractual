@regression @cli
Feature: Read contract and project options from contractual.yaml

  Background:
    Given .contractual/versions.json contains an empty object

  @R13C-01
  Scenario: The contracts array is the only top-level setting
    Given contractual.yaml declares only "api" as OpenAPI with lint disabled
    And petstore-base.yaml is at the configured path specs/api.yaml
    When I run "contractual lint"
    Then the exit code is 0
    And rereading contractual.yaml gives one contract named "api" of type "openapi"

  @R13C-02
  Scenario: Detect changes without requiring a changeset on each pull request
    Given the OpenAPI contract "api" uses petstore-base.yaml at specs/api.yaml with lint disabled
    And changeset autoDetect is true and requireOnPR is false
    When I run "contractual lint"
    Then the exit code is 0
    And contractual.yaml still has a changeset section with autoDetect true and requireOnPR false

  @R13C-03
  Scenario: Keep the selected AI model with all three features disabled
    Given the OpenAPI contract "api" uses petstore-base.yaml at specs/api.yaml with lint disabled
    And the AI provider is "anthropic" with model "claude-3-sonnet"
    And explain, changelog and enhance are all false
    When I run "contractual lint"
    Then the exit code is 0
    And contractual.yaml still has an ai section with provider "anthropic" and model "claude-3-sonnet"
    And explain, changelog and enhance each remain false

  @R13C-04
  Scenario: A glob points at a schema with lint disabled
    Given the JSON Schema contract "all-schemas" uses "schemas/*.json" with lint disabled
    And order-base.json is at schemas/order.json
    When I run "contractual lint"
    Then the exit code is 0
    And schemas/order.json still exists

  @R13C-24
  Scenario: Status preserves the contract's linter, compatibility tool and generator
    Given the OpenAPI contract "full-contract" uses petstore-base.yaml at specs/api.yaml
    And it specifies "spectral" for lint and "oasdiff" for breaking
    And its only generate command is "openapi-generator generate -i specs/api.yaml -g typescript-axios -o ./client"
    When I run "contractual status"
    Then the exit code is 0
    And the first contract in contractual.yaml still has lint "spectral" and breaking "oasdiff"
    And its generate list still contains exactly that command

  @R13C-25
  Scenario: Different contracts use different checks in the same project
    Given the OpenAPI contract "api" uses petstore-base.yaml at specs/api.yaml with lint "spectral"
    And the JSON Schema "events" uses order-base.json at schemas/events.json with lint and breaking disabled
    And changeset autoDetect and requireOnPR are true
    And AI provider "anthropic" has explain enabled and changelog disabled
    When I run "contractual status"
    Then the exit code is 0
    And contractual.yaml still has two contracts with lint "spectral" on the first
    And the second has lint false and breaking false
    And changeset autoDetect and AI explain are both true

  @R13C-26
  Scenario: A deeply nested OpenAPI file stays in place
    Given the OpenAPI contract "nested-api" uses petstore-base.yaml at src/contracts/api/v1/openapi.yaml with lint disabled
    When I run "contractual lint"
    Then the exit code is 0
    And src/contracts/api/v1/openapi.yaml still exists

  @R13C-27
  Scenario: A changeset policy can stand alone
    Given the OpenAPI contract "api" uses petstore-base.yaml at specs/api.yaml with lint disabled
    And changeset autoDetect is false and requireOnPR is true with no ai section
    When I run "contractual lint"
    Then the exit code is 0
    And contractual.yaml still has changeset autoDetect false and requireOnPR true
    And the ai section remains absent

  @R13C-28
  Scenario: AI explanations can stand alone
    Given the OpenAPI contract "api" uses petstore-base.yaml at specs/api.yaml with lint disabled
    And AI provider "anthropic" has explain enabled with no changeset section
    When I run "contractual lint"
    Then the exit code is 0
    And contractual.yaml still has AI provider "anthropic" and explain true
    And the changeset section remains absent
