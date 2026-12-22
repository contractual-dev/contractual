@regression @cli
Feature: Persist legacy prerelease state in .contractual/pre.json

  @R17-01
  Scenario: Save the starting version on entry to beta
    Given order-schema is recorded at 1.0.0
    When I run the legacy CLI with "pre enter beta"
    Then the command succeeds and announces entry into beta prerelease mode
    And pre.json exists with tag beta and initial version 1.0.0 for order-schema

  @R17-02
  Scenario: Record a valid entry time for alpha
    Given the JSON Schema named api is recorded at 2.5.0
    When I run the legacy CLI with "pre enter alpha"
    Then entry succeeds and pre.json records tag alpha and a parseable enteredAt date
    And its initialVersions contains only api at 2.5.0

  @R17-03
  Scenario: Refuse another entry while beta is active
    Given order-schema is recorded at 1.0.0
    When I successfully enter beta with "pre enter beta"
    And I run the legacy CLI with "pre enter alpha"
    Then the exit code is 1 and stdout reports prerelease mode is already active

  @R17-04
  Scenario: Enter beta before initialization
    Given an empty legacy workspace
    When I run the legacy CLI with "pre enter beta"
    Then the exit code is 1 and the output mentions a missing .contractual directory or initialization

  @R17-05
  Scenario: Remove the state file when leaving beta
    Given order-schema is recorded at 1.0.0
    When I run the legacy CLI with "pre enter beta"
    Then entry succeeds and .contractual/pre.json exists
    When I run the legacy CLI with "pre exit"
    Then the command succeeds, announces exit from prerelease mode and removes .contractual/pre.json

  @R17-06
  Scenario: Exit when no prerelease is active
    Given order-schema is configured without an active prerelease
    When I run the legacy CLI with "pre exit"
    Then the command succeeds and reports that prerelease mode is inactive

  @R17-07
  Scenario: Exit before initialization
    Given an empty legacy workspace
    When I run the legacy CLI with "pre exit"
    Then the exit code is 1 and the output mentions a missing .contractual directory or initialization

  @R17-08
  Scenario: Read the active release candidate tag
    Given order-schema is recorded at 1.0.0
    When I successfully enter release candidate mode with "pre enter rc"
    And I run the legacy CLI with "pre status"
    Then status succeeds and stdout includes rc and mentions the tag or prerelease

  @R17-09
  Scenario: Read inactive status
    Given order-schema is configured without an active prerelease
    When I run the legacy CLI with "pre status"
    Then the command succeeds and reports that prerelease mode is inactive

  @R17-10
  Scenario: Read prerelease status before initialization
    Given an empty legacy workspace
    When I run the legacy CLI with "pre status"
    Then the exit code is 1 and the output mentions a missing .contractual directory or initialization

  @R17-11
  Scenario: Apply a breaking change in beta
    Given order-schema removes a field from its 1.0.0 base snapshot
    When I successfully enter beta with "pre enter beta"
    And I write a major request in breaking.md and run "version --yes"
    Then versioning succeeds and the recorded order-schema version contains 2.0.0-beta

  @R17-12
  Scenario: Keep the beta label on a subsequent version
    Given order-schema is at 2.0.0-beta.0 after entering beta from 1.0.0
    And it adds an optional field to its base snapshot with a minor request in minor.md
    When I run the legacy CLI with "version --yes"
    Then versioning succeeds and the recorded order-schema version contains beta
