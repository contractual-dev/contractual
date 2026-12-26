@regression @cli
Feature: Propose version changes from edits to contracts
  Reviewers use the generated Markdown to see which contracts should advance and why.

  Scenario Outline: Propose a <bump> release after I have <edit>
    Given a 1.0.0 snapshot of order-schema
    And I have <edit> in the working copy
    When I run "contractual changeset"
    Then the command succeeds
    And the new Markdown changeset requests a <bump> release for order-schema
    And it has an order-schema heading and a bold <label> label

    @R04-01
    Examples:
      | edit                   | bump  | label      |
      | removed customer_email | major | [BREAKING] |

    @R04-02
    Examples:
      | edit                           | bump  | label   |
      | added optional tracking_number | minor | [minor] |

  @R04-06
  Scenario: Changing the representation of an amount requires a major release
    Given the 1.0.0 snapshot of order-schema defines amount as a string
    And the working copy defines amount as a number
    When I run "contractual changeset"
    Then the command succeeds
    And the new Markdown changeset requests a major release for order-schema

  @R04-08
  Scenario: Find the proposal to edit before committing it
    Given I have removed customer_email from order-schema since its 1.0.0 snapshot
    When I run "contractual changeset"
    Then the command succeeds
    And Contractual announces a new changeset
    And it points me to a .md file in .contractual/changesets

  @R04-04
  Scenario: Propose different increases for two contracts in one review
    Given order-schema and user-schema each have a 1.0.0 snapshot
    And I removed customer_email from order-schema and added optional tracking_number to user-schema
    When I run "contractual changeset"
    Then the command succeeds
    And one Markdown changeset requests a major release for order-schema and a minor release for user-schema
    And each contract has its own heading in that changeset

  @R04-09
  Scenario: Making goals optional relaxes a request but weakens a response guarantee
    Given response-api 1.0.0 promises goals in its responses
    And request-api 1.0.0 requires goals in its requests
    And I have made goals optional in both OpenAPI documents
    When I run "contractual changeset"
    Then the command succeeds
    And the changeset requests a major release for response-api and a minor release for request-api
    And the response-api section marks the change in bold as [BREAKING]
    And the request-api section marks the change in bold as [minor]

  Scenario Outline: Leave the changeset directory empty when order-schema <situation>
    Given order-schema <situation>
    When I run "contractual changeset"
    Then the command succeeds
    And Contractual reports no changes
    And no Markdown changesets remain pending

    @R04-05
    Examples:
      | situation                           |
      | has no recorded version or snapshot |

    @R04-03
    Examples:
      | situation                  |
      | matches its 1.0.0 snapshot |

    @R04-07
    Examples:
      | situation                                                                |
      | dropped customer_email since 1.0.0 but has compatibility checks disabled |
