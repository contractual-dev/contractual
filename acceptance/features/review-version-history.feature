@regression @cli
Feature: Review the next change against the version just recorded
  The legacy version command writes local snapshots. In the approval workflow,
  review-changesets.feature specifies when a proposal becomes the comparison baseline.

  @R07-01
  Scenario: Removing a field leads to a new baseline for future comparisons
    Given the first changeset for order requests a major release
    When I run "contractual version"
    Then the command succeeds
    And version 1.0.0 is announced and recorded for order
    And no Markdown changesets remain pending
    And the project has an order.json snapshot and a changelog entry for 1.0.0

    When I remove customer_email from order
    And I run "contractual changeset"
    Then the command succeeds
    And Contractual announces a new changeset
    And the generated Markdown proposes a major release

    When I run "contractual status"
    Then the command succeeds
    And the report shows a pending major release from 1.0.0 to 2.0.0

    When I run "contractual version"
    Then the command succeeds
    And version 2.0.0 is announced and recorded for order
    And the changelog covers both 2.0.0 and 1.0.0

    When I run "contractual breaking"
    Then the command succeeds
    And the report shows no outstanding breaking change

  @R07-02
  Scenario: Follow an initial release with a new field and a documentation fix
    Given order-schema matches its snapshot and has a first major release pending
    When I run "contractual version"
    Then the command succeeds
    And the recorded version of order-schema is 1.0.0

    When I add optional tracking_number to order-schema
    And I run "contractual changeset"
    Then the command succeeds
    When I run "contractual version"
    Then the command succeeds
    And the recorded version of order-schema is 1.1.0

    When I update the order description and request a patch
    And I run "contractual version"
    Then the command succeeds
    And the recorded version of order-schema is 1.1.1
    And the changelog lists 1.1.1, 1.1.0 and 1.0.0 in that order

  @R07-03
  Scenario: Two contracts start together and then move at different speeds
    Given one changeset requests the first major release of order-schema and user-schema
    When I run "contractual version"
    Then the command succeeds
    And both schemas are recorded at 1.0.0

    When I remove customer_email from order-schema and request a major release for orders alone
    And I run "contractual version"
    Then the command succeeds
    And order-schema moves to 2.0.0 while user-schema stays at 1.0.0

    When I run "contractual status"
    Then the command succeeds
    And I see order-schema at 2.0.0 alongside user-schema

  @R07-05
  Scenario: Asking for another proposal immediately after release finds nothing new
    Given order-schema is unchanged since its 1.0.0 snapshot
    When I run "contractual changeset"
    Then the command succeeds
    And Contractual reports no changes
    And no Markdown changesets remain pending

  @R07-04
  Scenario: A release cycle can finish without advancing any version
    Given order-schema is at 1.0.0 with no pending changesets
    When I run "contractual version"
    Then the command succeeds
    And Contractual reports there is no pending work to version
    And the recorded version of order-schema is 1.0.0
