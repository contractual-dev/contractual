@regression @cli
Feature: Manage a prerelease across multiple version changes
  The team uses .contractual/pre.json to remember which prerelease is active and where it started.

  @R17-01
  Scenario: Start a beta from the current orders release
    Given order-schema is recorded at 1.0.0
    When I run "contractual pre enter beta"
    Then the command succeeds
    And Contractual announces entry into beta prerelease mode
    And pre.json records beta as the tag and 1.0.0 as the starting version of order-schema

  @R17-02
  Scenario: Trace an alpha back to its start
    Given api is the only versioned JSON Schema and is at 2.5.0
    When I run "contractual pre enter alpha"
    Then the command succeeds
    And pre.json records alpha as the tag and a readable date in enteredAt
    And its only starting version is 2.5.0 for api

  @R17-08
  Scenario: Check which release candidate tag is active
    Given order-schema is recorded at 1.0.0
    When I run "contractual pre enter rc"
    Then the command succeeds
    When I run "contractual pre status"
    Then the command succeeds
    And the prerelease report identifies the rc tag

  @R17-03
  Scenario: An active beta prevents switching directly to alpha
    Given order-schema is recorded at 1.0.0
    When I run "contractual pre enter beta"
    Then the command succeeds
    When I run "contractual pre enter alpha"
    Then the command exits with code 1
    And Contractual explains that prerelease mode is already active

  @R17-11
  Scenario: A breaking change during beta targets the next major release
    Given I have removed customer_email from order-schema since its 1.0.0 snapshot
    When I run "contractual pre enter beta"
    Then the command succeeds
    When I request a major release in breaking.md
    And I run "contractual version --yes"
    Then the command succeeds
    And the recorded version of order-schema includes 2.0.0-beta

  @R17-12
  Scenario: A later feature stays on the beta track
    Given order-schema entered beta from 1.0.0 and is now at 2.0.0-beta.0
    And minor.md requests a minor release for adding optional tracking_number
    When I run "contractual version --yes"
    Then the command succeeds
    And the recorded version of order-schema still carries the beta label

  @R17-05
  Scenario: Leave beta and clear the saved prerelease
    Given order-schema is recorded at 1.0.0
    When I run "contractual pre enter beta"
    Then the command succeeds
    And the project has a .contractual/pre.json file
    When I run "contractual pre exit"
    Then the command succeeds
    And Contractual announces that it has left prerelease mode
    And .contractual/pre.json is gone

  Scenario Outline: <action> when the project is already outside prerelease mode
    Given order-schema is configured without an active prerelease
    When I run "contractual pre <command>"
    Then the command succeeds
    And Contractual reports that prerelease mode is inactive

    @R17-09
    Examples:
      | action       | command |
      | Check status | status  |

    @R17-06
    Examples:
      | action       | command |
      | Request exit | exit    |

  Scenario Outline: A project must be initialized before I can <action>
    Given I am in an empty directory
    When I run "contractual pre <command>"
    Then the command exits with code 1
    And the message points me to the missing .contractual directory or project initialization

    @R17-04
    Examples:
      | action     | command    |
      | enter beta | enter beta |

    @R17-10
    Examples:
      | action                  | command |
      | check prerelease status | status  |

    @R17-07
    Examples:
      | action                | command |
      | exit prerelease mode | exit    |
