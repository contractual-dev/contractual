@acceptance @cli @J1 @C01
Feature: Adopt an existing repository without duplicating its schemas

  Rule: Discover first and write only selected registrations

    @R01-01 @R01-02 @R01-03 @R01-06
    Scenario: A team previews both the service API and an event schema
      Given an application with two existing schemas and no workspace
      When I run "contractual project init --dry-run --format json"
      Then discovery offers Payments and Order with their original paths
      But neither the application nor the workspace has changed

    @R01-05
    Scenario: Discovery before the team has written a schema
      Given an empty checkout
      When I run "contractual project init --dry-run --format json"
      Then discovery reports no candidates and leaves no workspace

    @R19-01 @R19-03
    Scenario Outline: Register only Payments using <command>
      Given an application with two existing schemas and no workspace
      When I register Payments at 2.4.0 using "<command>"
      Then the terminal confirms registration of payments-api at 2.4.0
      And the workspace records the original Payments path and the exact initial version
      And the initial changeset names Payments without a version bump
      But there is no snapshot, duplicate source or registration for Order
      And the original application files have identical bytes

      Examples:
        | command      |
        | project init |
        | init         |

  Rule: Existing registrations and ambiguous input cannot be overwritten

    @R19-02 @R19-04 @R19-05
    Scenario Outline: Reject an unattended setup with <problem>
      Given an application with two existing schemas and no workspace
      When I run "contractual project init <options>"
      Then setup fails without creating a workspace or changing the application

      Examples:
        | problem                      | options                                                                    |
        | no initial version           | --yes --name payments --path services/payments/openapi.yaml                 |
        | no source                    | --yes --name payments --initial-version 2.4.0                               |
        | a retired versioning flag    | --yes --name payments --initial-version 2.4.0 --versioning independent      |
        | a retired fixed group        | --yes --name payments --initial-version 2.4.0 --versioning fixed            |

    @R01-04 @R19-06
    Scenario: A second invocation cannot silently replace a version
      Given an application with two existing schemas and no workspace
      And I register Payments at 2.4.0 using "project init"
      When I try to register the same contract at 4.0.0
      Then registration fails and all files retain their original bytes

    @R19-07 @R19-08
    Scenario: An old snapshot project needs an explicit migration
      Given an application with two existing schemas and no workspace
      And a legacy list configuration and saved snapshot
      When I try to register the same contract at 4.0.0
      Then registration fails and all files retain their original bytes
