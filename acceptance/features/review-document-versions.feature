@regression @cli
Feature: Keep a contract's declared version in step with its release
  Readers of the document should be able to find the version in the place its format provides.

  Rule: Set the first version when a contract joins the project

    @R21-22
    Scenario: Register a draft API at its agreed starting version
      Given the project has no contracts or recorded versions
      And specs/api.yaml is an OpenAPI document declaring 0.0.0
      When I add it as my-api with initial version 1.0.0, automatic confirmation and validation skipped
      Then the command succeeds
      And specs/api.yaml declares info.version 1.0.0
      And the new snapshot my-api.yaml also declares info.version 1.0.0

    @R21-15
    Scenario: Apply a first major release when no version has been recorded
      Given the OpenAPI document for api and its YAML snapshot both declare 0.0.0
      And api has no recorded version and a major release is pending
      When I run "contractual version"
      Then the command succeeds
      And the document declares info.version 1.0.0
      And the recorded version of api is 1.0.0

    Scenario Outline: Supply a missing version when the <format> document <gap>
      Given the OpenAPI <format> document <gap>
      And a <change> release is pending from the recorded version <current>
      When I run "contractual version"
      Then the command succeeds
      And the document has an info section with version <next>

      @R21-09
      Examples:
        | format | gap                        | change | current | next  |
        | YAML   | has info without a version | minor  | 0.0.0   | 0.1.0 |

      @R21-10
      Examples:
        | format | gap                 | change | current | next  |
        | YAML   | has no info section | major  | 0.0.0   | 1.0.0 |

      @R21-11
      Examples:
        | format | gap                        | change | current | next  |
        | JSON   | has info without a version | patch  | 1.0.0   | 1.0.1 |

  Rule: Reflect the chosen release in the OpenAPI document

    Scenario Outline: Apply a <change> increase to <current>
      Given the OpenAPI YAML document is at <current> with a <change> release pending
      When I run "contractual version"
      Then the command succeeds
      And the document declares info.version <next>

      @R21-12
      Examples:
        | change | current | next  |
        | patch  | 1.2.3   | 1.2.4 |

      @R21-13
      Examples:
        | change | current | next  |
        | minor  | 1.2.3   | 1.3.0 |

      @R21-14
      Examples:
        | change | current | next  |
        | major  | 2.5.3   | 3.0.0 |

    @R21-16
    Scenario: Three pending changes lead to the highest requested version
      Given the OpenAPI YAML document is at 1.0.0
      And separate changesets request a patch, a minor release and a major release
      When I run "contractual version"
      Then the command succeeds
      And the document declares info.version 2.0.0

    @R21-19
    Scenario: A prerelease carries the same beta identifier everywhere
      Given the OpenAPI YAML document for api is recorded at 1.0.0
      When I run "contractual pre enter beta"
      Then the command succeeds
      When I request a minor release for api
      And I run "contractual version --yes"
      Then the command succeeds
      And the document's info.version begins with 1.1.0-beta
      And the recorded version of api matches that entire value

    @R21-02
    Scenario: Preserve the author's comments around a YAML version
      Given the OpenAPI YAML includes the comments "# My API spec" and "# Current version"
      And a patch is pending for version 1.0.0
      When I run "contractual version"
      Then the command succeeds
      And the YAML reads "version: 1.0.1"
      And both original comments are still in the file

  Rule: Save the version in the right place for each format

    @R21-01
    Scenario: The release record determines the next version of Petstore
      Given Petstore's OpenAPI YAML and snapshot declare 1.0.27
      And a minor release is pending from the recorded version 1.0.0
      When I run "contractual version"
      Then the command succeeds
      And the document and its snapshot both declare info.version 1.1.0

    @R21-03
    Scenario: A major OpenAPI release updates both JSON copies
      Given the OpenAPI JSON document and snapshot match at 2.0.0
      And a major release is pending
      When I run "contractual version"
      Then the command succeeds
      And the document and its snapshot both declare info.version 3.0.0

    @R21-20
    Scenario: Readers of an event contract find its release under info
      Given events is an AsyncAPI 2.6.0 document at 1.0.0 with a minor release pending
      When I run "contractual version"
      Then the command succeeds
      And the document and its snapshot both declare info.version 1.1.0

    @R21-21
    Scenario: Readers of a data contract find its release at the top level
      Given data-contract is an ODCS 3.0.0 document at 1.0.0 with a minor release pending
      When I run "contractual version"
      Then the command succeeds
      And the document and its snapshot both declare a top-level version of 1.1.0

    @R21-04
    Scenario: The project keeps the release number outside a JSON Schema
      Given order is a JSON Schema at 1.0.0 with a minor release pending
      When I run "contractual version"
      Then the command succeeds
      And the order schema is byte-for-byte unchanged
      And the recorded version of order is 1.1.0

    @R21-18
    Scenario: One release covers an OpenAPI document and a JSON Schema
      Given one changeset requests minor releases for OpenAPI api and JSON Schema order, both at 1.0.0
      When I run "contractual version"
      Then the command succeeds
      And the api document declares info.version 1.1.0
      And the order schema is byte-for-byte unchanged
      And both api and order are recorded at 1.1.0

    @R21-17
    Scenario: Two APIs sharing a proposal keep their own versions
      Given one changeset requests a minor release for orders-api from 1.0.0 and a patch for users-api from 2.0.0
      And both are OpenAPI YAML documents
      When I run "contractual version"
      Then the command succeeds
      And the orders-api document declares 1.1.0 and the users-api document declares 2.0.1
      And their snapshots declare 1.1.0 for orders-api and 2.0.1 for users-api

  Rule: Teams can manage document versions separately

    @R21-05
    Scenario: Petstore keeps its own version numbering
      Given Petstore declares 1.0.27 and has syncVersion disabled
      And a minor release is pending from the recorded version 1.0.0
      When I run "contractual version"
      Then the command succeeds
      And Petstore still declares info.version 1.0.27
      And the recorded version of petstore is 1.1.0

    @R21-06
    Scenario: Only one API in a shared release opts out
      Given synced-api and unsynced-api are OpenAPI documents at 1.0.0 sharing a minor release request
      And only unsynced-api has syncVersion disabled
      When I run "contractual version"
      Then the command succeeds
      And synced-api declares 1.1.0 while unsynced-api still declares 1.0.0
      And the recorded versions of both APIs are 1.1.0

    @R21-07
    Scenario: Leave the source alone for this release with the default project settings
      Given api uses the default synchronization settings for its OpenAPI YAML
      And a minor release is pending from version 1.0.0
      When I run "contractual version --no-sync-version"
      Then the command succeeds
      And the document still declares info.version 1.0.0
      And the recorded version of api is 1.1.0

    @R21-08
    Scenario: Suppress an explicitly enabled document update for this release
      Given api has syncVersion enabled for its OpenAPI YAML
      And a minor release is pending from version 1.0.0
      When I run "contractual version --no-sync-version"
      Then the command succeeds
      And the document still declares info.version 1.0.0
