@regression @cli
Feature: Apply legacy changesets to shared versions, snapshots and changelog

  @R05-01
  Scenario: Consume a minor request for an optional notes field
    Given add-notes-field.md requests a minor for order-schema at 1.0.0
    When I run the legacy CLI with "version"
    Then versioning succeeds and prints the transition from 1.0.0 to 1.1.0
    And versions.json records order-schema at 1.1.0 with a released value
    And the order-schema JSON snapshot exists and add-notes-field.md is gone
    And CHANGELOG.md includes "# Changelog", "[order-schema] v1.1.0" and "Added optional notes field"

  @R05-02
  Scenario: Keep all three descriptions when the major bump wins
    Given api-schema at 2.5.3 has patch, minor and major changesets
    When I run the legacy CLI with "version"
    Then versioning succeeds, records 3.0.0 and leaves no Markdown changesets
    And the changelog includes v3.0.0, "Fixed typo", "Added new optional field" and "Removed deprecated endpoint"

  @R05-03
  Scenario: Leave the changelog absent when there is nothing to version
    Given order-schema is at 1.0.0 with no pending changesets
    When I run the legacy CLI with "version"
    Then versioning succeeds and reports no changesets or nothing to do
    And order-schema remains at 1.0.0 and CHANGELOG.md does not exist

  @R05-04
  Scenario: Apply the first major to an unversioned schema
    Given new-api has no recorded version and initial-release.md requests a major
    When I run the legacy CLI with "version"
    Then versioning succeeds and prints the transition from 0.0.0 to 1.0.0
    And new-api is recorded at 1.0.0 with a JSON snapshot
    And CHANGELOG.md exists and includes "[new-api] v1.0.0" and "Initial release"

  @R05-05
  Scenario: Put the new entry before the previous release
    Given api at 1.0.0 has a changelog describing core features and authentication
    And add-feature.md requests a minor for pagination
    When I run the legacy CLI with "version"
    Then versioning succeeds and records api at 1.1.0
    And "[api] v1.1.0" precedes "[api] v1.0.0" in the changelog
    And it includes "Added pagination support", "Initial release with core features" and "Added authentication support"

  @R05-06
  Scenario: Update two contracts independently from one file
    Given shared-update.md requests a minor for orders-api at 1.0.0 and a patch for users-api at 2.0.0
    When I run the legacy CLI with "version"
    Then versioning succeeds and records orders-api at 1.1.0 and users-api at 2.0.1
    And both contracts have JSON snapshots
    And the changelog includes "[orders-api] v1.1.0" and "[users-api] v2.0.1"
    And it includes "Added bulk operations endpoint" and "Fixed validation message"

  @R05-07
  Scenario: Preserve a mixed request that names an unknown contract
    Given mixed-update.md requests a minor for existing-api at 1.0.0 and a major for nonexistent-api
    When I run the legacy CLI with "version"
    Then versioning fails and existing-api stays at 1.0.0 with no version entry for nonexistent-api
    And only mixed-update.md remains pending and CHANGELOG.md is absent

  @R22R-01
  Scenario: Reject unsupported fixed versioning before consuming the request
    Given api has fixed versioning, version 1.0.0 and a pending minor in change.md
    When I run the legacy CLI with "version --yes"
    Then versioning fails and stderr contains "Fixed versioning is not implemented"
    And versions.json retains its exact original bytes and change.md still exists
