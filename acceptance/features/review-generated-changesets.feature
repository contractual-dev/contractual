@regression @cli
Feature: Generate changesets from legacy snapshots

  @R04-01
  Scenario: Request a major bump for a removed field
    Given order-schema removes a field from its 1.0.0 base snapshot
    When I run the legacy CLI with "changeset"
    Then generation succeeds and the first Markdown changeset requests a major for order-schema
    And it contains an order-schema heading and a bold [BREAKING] label

  @R04-02
  Scenario: Request a minor bump for an optional field
    Given order-schema adds an optional field to its 1.0.0 base snapshot
    When I run the legacy CLI with "changeset"
    Then generation succeeds and the first Markdown changeset requests a minor for order-schema
    And it contains an order-schema heading and a bold [minor] label

  @R04-03
  Scenario: Leave an unchanged contract alone
    Given order-schema at 1.0.0 and its snapshot both contain the base order fixture
    When I run the legacy CLI with "changeset"
    Then generation succeeds, reports no changes and leaves no Markdown changesets

  @R04-04
  Scenario: Record two different bumps in one changeset
    Given order-schema and user-schema share the base order snapshot at 1.0.0
    And order-schema removes a field while user-schema adds an optional field
    When I run the legacy CLI with "changeset"
    Then generation succeeds and the first Markdown changeset contains both contract headings
    And it requests a major for order-schema and a minor for user-schema

  @R04-05
  Scenario: Skip a first version without a baseline
    Given the base order-schema has no snapshot and versions.json is empty
    When I run the legacy CLI with "changeset"
    Then generation succeeds, reports no changes and leaves no Markdown changesets

  @R04-06
  Scenario: Request a major bump for a changed type
    Given order-schema changes a field type from its 1.0.0 base snapshot
    When I run the legacy CLI with "changeset"
    Then generation succeeds and the first Markdown changeset requests a major for order-schema

  @R04-07
  Scenario: Honor disabled breaking checks during generation
    Given order-schema removes a field from its 1.0.0 base snapshot
    And breaking checks are disabled for order-schema
    When I run the legacy CLI with "changeset"
    Then generation succeeds, reports no changes and leaves no Markdown changesets

  @R04-08
  Scenario: Show where to find the new changeset
    Given order-schema removes a field from its 1.0.0 base snapshot
    When I run the legacy CLI with "changeset"
    Then generation succeeds and stdout announces a created changeset mentioning .contractual/changesets and .md

  @R04-09
  Scenario: Making goals optional affects requests and responses differently
    Given response-api and request-api have the required-properties OpenAPI snapshot at 1.0.0
    And goals becomes optional in responses for response-api and in requests for request-api
    When I run the legacy CLI with "changeset"
    Then generation succeeds and the Markdown requests a response-api major and a request-api minor
    And a bold [BREAKING] follows the response-api heading and a bold [minor] follows the request-api heading
