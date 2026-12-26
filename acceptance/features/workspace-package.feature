@acceptance @cli @J4 @C16
Feature: Opt one existing contract into npm packaging

  Background:
    Given Payments at 2.4.0 and Orders at 1.8.2 are Git-only
    And I monitor registry writes and the existing approval history

  Scenario: Choose a different package name from the suggestion
    When I run "contractual package init" for Payments
    And I replace its suggestion with "@acme/payments-public" and confirm
    Then only the Payments directory gains a package.json
    And it names "@acme/payments-public" at version 2.4.0
    And there are no registry writes or new approvals

  Scenario Outline: No implicit publication identity
    When I run "contractual package init" for Payments <choice>
    Then neither contract opts into npm
    And there are no registry writes or new approvals

    Examples:
      | choice                                       |
      | without confirming the suggested name         |
      | unattended without an explicit package name   |
      | with the unscoped package name payments-api   |

  Scenario: Supply an explicit scoped name in automation
    When I initialize the Payments package unattended as "@acme/payments-api"
    Then only Payments gets a package manifest for "@acme/payments-api" at 2.4.0
    And there are no prompts, registry writes or new approvals

  # J4 continues with the live npm link check in registry-native-tools.feature.
