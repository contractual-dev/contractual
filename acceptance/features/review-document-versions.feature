@regression @cli
Feature: Synchronize document versions during legacy versioning

  @R21-01
  Scenario: Update the Petstore YAML document and its snapshot
    Given Petstore has a matching snapshot and a minor request from recorded version 1.0.0
    When I run the legacy CLI with "version"
    Then versioning succeeds and both Petstore YAML files have info.version 1.1.0

  @R21-02
  Scenario: Keep comments around a YAML version edit
    Given an OpenAPI YAML document at 1.0.0 with a title comment, a version comment and a patch request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the file still contains "# My API spec" and "# Current version"
    And it contains the text "version: 1.0.1"

  @R21-03
  Scenario: Update the JSON document and its snapshot
    Given an OpenAPI JSON document at 2.0.0 with a matching snapshot and a major request
    When I run the legacy CLI with "version"
    Then versioning succeeds and both OpenAPI JSON files have info.version 3.0.0

  @R21-04
  Scenario: Keep version data outside JSON Schema
    Given order is a JSON Schema at 1.0.0 with a minor request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the order schema retains its original bytes
    And versions.json records order at 1.1.0

  @R21-05
  Scenario: Honor a contract that disables synchronization
    Given Petstore declares 1.0.27 but is recorded at 1.0.0 with syncVersion disabled
    And a minor change is pending for Petstore
    When I run the legacy CLI with "version"
    Then versioning succeeds and Petstore retains info.version 1.0.27
    And versions.json records petstore at 1.1.0

  @R21-06
  Scenario: Synchronize only one of two OpenAPI files
    Given synced-api and unsynced-api at 1.0.0 share one minor request for both
    And only unsynced-api disables synchronization
    When I run the legacy CLI with "version"
    Then versioning succeeds and the documents show 1.1.0 for synced-api and 1.0.0 for unsynced-api
    And versions.json records both contracts at 1.1.0

  @R21-07
  Scenario: Suppress automatic synchronization on the command line
    Given an OpenAPI YAML document at 1.0.0 with default settings and a minor request
    When I run the legacy CLI with "version --no-sync-version"
    Then versioning succeeds and the document retains info.version 1.0.0
    And versions.json records api at 1.1.0

  @R21-08
  Scenario: Override explicit synchronization on the command line
    Given an OpenAPI YAML document at 1.0.0 with syncVersion enabled and a minor request
    When I run the legacy CLI with "version --no-sync-version"
    Then versioning succeeds and the document retains info.version 1.0.0

  @R21-09
  Scenario: Fill a missing YAML version
    Given an OpenAPI YAML document with info but no version is recorded at 0.0.0 with a minor request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the YAML document has info.version 0.1.0

  @R21-10
  Scenario: Create the entire YAML info section
    Given an OpenAPI YAML document without info is recorded at 0.0.0 with a major request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the document has an info section with version 1.0.0

  @R21-11
  Scenario: Fill a missing version in JSON
    Given an OpenAPI JSON document without info.version is recorded at 1.0.0 with a patch request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the JSON document has info.version 1.0.1

  @R21-12
  Scenario: Synchronize a patch
    Given an OpenAPI YAML document at 1.2.3 with a patch request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the YAML document has info.version 1.2.4

  @R21-13
  Scenario: Synchronize a minor and reset the patch
    Given an OpenAPI YAML document at 1.2.3 with a minor request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the YAML document has info.version 1.3.0

  @R21-14
  Scenario: Synchronize a major and reset the minor and patch
    Given an OpenAPI YAML document at 2.5.3 with a major request
    When I run the legacy CLI with "version"
    Then versioning succeeds and the YAML document has info.version 3.0.0

  @R21-15
  Scenario: Record a first version from an implicit starting point
    Given the OpenAPI YAML document and snapshot declare 0.0.0 with no recorded version
    And a major is requested for api
    When I run the legacy CLI with "version"
    Then versioning succeeds and both the document and versions.json record 1.0.0

  @R21-16
  Scenario: Write the highest of three pending requests
    Given an OpenAPI YAML document at 1.0.0 with separate patch, minor and major requests
    When I run the legacy CLI with "version"
    Then versioning succeeds and the YAML document has info.version 2.0.0

  @R21-17
  Scenario: Update two documents and their individual snapshots
    Given one changeset requests a minor for orders-api at 1.0.0 and a patch for users-api at 2.0.0
    When I run the legacy CLI with "version"
    Then versioning succeeds and both the Orders YAML and its snapshot declare 1.1.0
    And both the Users YAML and its snapshot declare 2.0.1

  @R21-18
  Scenario: Update OpenAPI alongside an untouched JSON Schema
    Given one changeset requests minors for OpenAPI api and JSON Schema order at 1.0.0
    When I run the legacy CLI with "version"
    Then versioning succeeds, api declares 1.1.0 and order retains its original schema bytes
    And versions.json records api and order at 1.1.0

  @R21-19
  Scenario: Keep the beta version consistent across the document and the version file
    Given an OpenAPI YAML document recorded at 1.0.0
    When I successfully enter beta with "pre enter beta"
    And I request a minor for api and run "version --yes"
    Then versioning succeeds and info.version begins with 1.1.0-beta
    And versions.json records exactly the same version for api

  @R21-20
  Scenario: Synchronize the AsyncAPI version after a minor request
    Given events uses AsyncAPI 2.6.0 with version 1.0.0 and a minor request
    When I run the legacy CLI with "version"
    Then versioning succeeds and both the events document and snapshot have info.version 1.1.0

  @R21-21
  Scenario: Synchronize a top-level ODCS version
    Given data-contract uses ODCS 3.0.0 with version 1.0.0 and a minor request
    When I run the legacy CLI with "version"
    Then versioning succeeds and both the ODCS document and snapshot have top-level version 1.1.0

  @R21-22
  Scenario: Set the starting version in a newly registered document
    Given the legacy contract list and versions.json are empty
    And specs/api.yaml is an OpenAPI document declaring 0.0.0
    When I run the legacy CLI with "contract add --name my-api --type openapi --path specs/api.yaml --initial-version 1.0.0 --yes --skip-validation"
    Then addition succeeds, .contractual/snapshots/my-api.yaml exists and both files declare info.version 1.0.0
