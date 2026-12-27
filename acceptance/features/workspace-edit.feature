@acceptance @cli @J1
Feature: Check and maintain Acme's local contracts

  Background:
    Given the native CLI runs without Node or npm in a clean checkout
    And Payments and Orders have version files declaring 2.4.0 and 1.8.2 respectively

  @C06
  Scenario: Lint a nested reference relative to its own document
    Given Payments openapi.yaml references components/Money.yaml
    And Money references ../common/Currency.yaml
    When I lint Payments with "contractual contract lint"
    Then the valid documents pass the configured rules
    When I remove Currency and lint Payments again
    Then lint fails and points to the broken Currency reference in Money.yaml
    And neither run attempts a network lookup

  @C09
  Scenario: Repair only the selected contract
    Given the Payments and Orders manifests still say 2.3.0 and 1.8.1 respectively
    And the Payments OpenAPI version is 1.0.0 with synchronization disabled
    And both contracts have pending changesets
    When I run "contractual contract sync payments-api"
    Then the only edit is the Payments manifest version changing to 2.4.0
    When I repeat the same sync
    Then every file remains byte-for-byte identical to the result of the first sync
    And neither run makes a registry request

  @C09
  Scenario: Repair all contracts from their individual version files
    Given the Payments and Orders manifests still say 2.3.0 and 1.8.1 respectively
    And the Payments OpenAPI version is 1.0.0 with synchronization enabled
    When I run "contractual contract sync --all"
    Then the Payments manifest and OpenAPI version become 2.4.0
    And the Orders manifest version becomes 1.8.2
    And no other file, pending changeset or approval changes
    And the CLI makes no registry request

  @C09
  Scenario Outline: Refuse repair without a valid selection and authority
    Given the Payments manifest version needs repair
    When I request a sync <condition>
    Then the command fails for <reason> without editing files or contacting a registry

    Examples:
      | condition                               | reason                   |
      | without a name or --all                 | missing selection        |
      | for Payments with malformed version.json | invalid version authority |
      | for Payments with no version.json        | missing version authority |

  @C05 @DM3 @DM4
  Scenario Outline: Move Payments out of discovery without losing its files
    Given Payments has nested documents, previous approvals and a published package
    And no pending change or service declaration references Payments
    When I use "contractual contract remove" for Payments <choice>
    Then every relative path and byte from Payments is preserved under <destination> at the repository root
    And only Orders is still discovered and its files are unchanged
    And prior approvals remain intact and no registry write was attempted

    Examples:
      | choice                                 | destination |
      | with the default destination           | payments-api/                      |
      | with the destination archive/payments-api/ | archive/payments-api/          |

  @C05 @DM4 @DM5 @DM6
  Scenario Outline: Stop before a destructive or unresolved move
    Given the only blocker is <blocker>
    When I request removal of <contract>
    Then removal fails and identifies <blocker>
    And neither contract directory, the destination, contractual.yaml nor any changeset changes
    And the CLI makes no registry write

    Examples:
      | contract  | blocker                                        |
      | Inventory | a missing local Inventory contract             |
      | Payments  | a destination file that would be overwritten   |
      | Payments  | a pending changeset shared with Orders         |
      | Payments  | a service declaration referring to Payments    |
