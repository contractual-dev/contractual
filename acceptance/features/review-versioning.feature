@regression @cli
Feature: Turn pending changesets into version history
  The team records versions in versions.json, saves contract snapshots and shares one CHANGELOG.md.

  @R05-04
  Scenario: Give a new API its first public version
    Given new-api has no recorded version
    And initial-release.md requests a major release described as "Initial release of the API"
    When I run "contractual version"
    Then the command succeeds
    And the recorded version of new-api is 1.0.0
    And new-api has a JSON snapshot
    And the changelog includes "[new-api] v1.0.0" and "Initial release"
    And the terminal shows the move from 0.0.0 to 1.0.0

  @R05-01
  Scenario: Record the addition of optional notes to orders
    Given order-schema is at 1.0.0
    And add-notes-field.md requests a minor release described as "Added optional notes field to order"
    When I run "contractual version"
    Then the command succeeds
    And order-schema is recorded at 1.1.0 with the released field filled in
    And order-schema has a JSON snapshot
    And the new changelog has a Changelog heading and an entry for "[order-schema] v1.1.0"
    And the entry describes "Added optional notes field"
    And add-notes-field.md is no longer pending
    And the terminal shows the move from 1.0.0 to 1.1.0

  @R05-02
  Scenario: The largest change sets the version while every change gets a release note
    Given api-schema is at 2.5.3 with three pending changesets
      | release | description                 |
      | patch   | Fixed typo                  |
      | minor   | Added new optional field    |
      | major   | Removed deprecated endpoint |
    When I run "contractual version"
    Then the command succeeds
    And the recorded version of api-schema is 3.0.0
    And no Markdown changesets remain pending
    And the changelog includes v3.0.0 and all three descriptions

  @R05-05
  Scenario: Readers see the new pagination release before the original release
    Given the changelog for api 1.0.0 lists "Initial release with core features" and "Added authentication support"
    And add-feature.md requests a minor release described as "Added pagination support"
    When I run "contractual version"
    Then the command succeeds
    And the recorded version of api is 1.1.0
    And the changelog includes the pagination note and both original notes
    And "[api] v1.1.0" appears before "[api] v1.0.0"

  @R05-06
  Scenario: One team adds bulk orders while another fixes a validation message
    Given shared-update.md describes these changes
      | contract   | current | release | description                    |
      | orders-api | 1.0.0   | minor   | Added bulk operations endpoint |
      | users-api  | 2.0.0   | patch   | Fixed validation message       |
    When I run "contractual version"
    Then the command succeeds
    And the recorded versions are 1.1.0 for orders-api and 2.0.1 for users-api
    And both APIs have JSON snapshots
    And the changelog lists "[orders-api] v1.1.0" and "[users-api] v2.0.1"
    And both descriptions from shared-update.md appear in the changelog

  @R05-03
  Scenario: Running version with an empty queue leaves the project alone
    Given order-schema is at 1.0.0 with no changesets or changelog
    When I run "contractual version"
    Then the command succeeds
    And the recorded version of order-schema is still 1.0.0
    And no changelog is created
    And Contractual reports that there is nothing to version

  @R05-07
  Scenario: A mistaken contract name holds up the whole proposal
    Given existing-api is at 1.0.0 and nonexistent-api is unknown
    And mixed-update.md requests a minor release for existing-api and a major release for nonexistent-api
    When I run "contractual version"
    Then the command fails
    And existing-api stays at 1.0.0 and nonexistent-api has no recorded version
    And mixed-update.md is still the only pending changeset
    And no changelog is created

  @R22R-01
  Scenario: Automatic confirmation cannot override an unsupported versioning policy
    Given api uses fixed versioning and is at 1.0.0
    And change.md requests a minor release
    When I run "contractual version --yes"
    Then the command fails
    And the error reads "Fixed versioning is not implemented"
    And versions.json is byte-for-byte unchanged
    And change.md is still pending
