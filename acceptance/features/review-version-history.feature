@regression @cli
Feature: Follow a legacy project through successive version changes

  @R07-01
  Scenario: Compare against the snapshot created by the previous release
    Given the base order schema named order has an initial major request
    When I run the legacy CLI with "version"
    Then versioning succeeds, prints 1.0.0 and records order at 1.0.0
    And no Markdown requests remain, order.json is saved as a snapshot and CHANGELOG.md contains 1.0.0
    When I remove a field from order and run "changeset"
    Then generation succeeds, announces a created changeset and the first Markdown file mentions major
    When I run the legacy CLI with "status"
    Then status succeeds and shows pending, major, 1.0.0 and 2.0.0
    When I run the legacy CLI with "version"
    Then versioning succeeds, prints 2.0.0 and records order at 2.0.0
    And the changelog contains both 2.0.0 and 1.0.0
    When I run the legacy CLI with "breaking"
    Then the check succeeds and reports no change or no breaking change

  @R07-02
  Scenario: Retain three successive versions in reverse order
    Given the base order-schema has a matching snapshot and an initial major request
    When I run the legacy CLI with "version"
    Then versioning succeeds and records order-schema at 1.0.0
    When I add an optional field and successfully generate a request with "changeset"
    And I run the legacy CLI with "version"
    Then versioning succeeds and records order-schema at 1.1.0
    When I use the changed-description fixture, write a patch request and run "version"
    Then versioning succeeds and records order-schema at 1.1.1
    And the changelog lists 1.1.1 before 1.1.0 before 1.0.0

  @R07-03
  Scenario: Advance one of two contracts after a shared first version
    Given order-schema and user-schema have one initial major request for both
    When I run the legacy CLI with "version"
    Then versioning succeeds and records both schemas at 1.0.0
    When I remove a field from order-schema, request a major for it alone and run "version"
    Then versioning succeeds and records order-schema at 2.0.0 and user-schema at 1.0.0
    When I run the legacy CLI with "status"
    Then status succeeds and lists order-schema, 2.0.0 and user-schema

  @R07-04
  Scenario: Report no pending work on an idle release cycle
    Given order-schema is at 1.0.0 with no pending changesets
    When I run the legacy CLI with "version"
    Then versioning succeeds, reports no pending work or nothing to version and keeps 1.0.0

  @R07-05
  Scenario: Detect no new intent after a release with matching files
    Given order-schema at 1.0.0 and its snapshot both contain the base order fixture
    When I run the legacy CLI with "changeset"
    Then generation succeeds, mentions no change and leaves no Markdown changesets
