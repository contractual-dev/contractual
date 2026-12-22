@regression @cli
Feature: Review OpenAPI compatibility and explain findings
  The legacy commands compare a working document with a saved snapshot.
  Text fragments in messages are matched without regard to case.

  @R10-01
  Scenario: Remove a Petstore endpoint
    Given the current Petstore document drops an endpoint from petstore-base.yaml
    When I run "contractual breaking"
    Then the command exits with 1 and stdout mentions "breaking"

  @R10-02
  Scenario: Add a Petstore endpoint
    Given the current Petstore document adds an endpoint to petstore-base.yaml
    When I run "contractual breaking"
    Then the command exits with 0 and stdout mentions non-breaking, minor or no breaking changes

  @R10-03
  Scenario: Keep Petstore unchanged
    Given the current Petstore document is identical to petstore-base.yaml
    When I run "contractual breaking"
    Then the command exits with 0 and stdout indicates no change, no breaking change or identical documents

  @R10-04
  Scenario: Change a Petstore response type
    Given a response type differs from petstore-base.yaml
    When I run "contractual breaking"
    Then the command exits with 1 and stdout mentions "breaking"

  @R10-05
  Scenario: Edit a Petstore description alone
    Given only a description differs from petstore-base.yaml
    When I run "contractual breaking"
    Then the command exits with 0

  @R10-06
  Scenario: Identify the affected contract in the JSON report
    Given the current Petstore document drops an endpoint from petstore-base.yaml
    When I run "contractual breaking --format json"
    Then stdout parses as JSON with hasBreaking set to true
    And results is a nonempty array whose first contract is "petstore"

  @R10-07
  Scenario: Weaken a response guarantee
    Given the Agents response makes the previously required goals property optional
    When I run "contractual breaking --format json"
    Then the command exits with 1 and the JSON report sets hasBreaking to true
    And the first result suggests a major bump

  @R10-08
  Scenario: Relax a request requirement
    Given the Agents request makes the previously required goals property optional
    When I run "contractual breaking --format json"
    Then the command exits with 0 and the JSON report sets hasBreaking to false
    And the first result suggests a minor bump

  @R11O-01
  Scenario: Remove an OpenAPI 3.1 endpoint
    Given Petstore 3.1 loses an endpoint
    When I run "contractual breaking"
    Then the command exits with 1 and stdout mentions "breaking"

  @R11O-02
  Scenario: Narrow an OpenAPI 3.1 type array
    Given Petstore 3.1 accepts fewer types in a type array
    When I run "contractual breaking"
    Then the command exits with 1 and stdout mentions "breaking"

  @R11O-03
  Scenario: Widen an OpenAPI 3.1 type array
    Given Petstore 3.1 accepts more types in a type array
    When I run "contractual breaking"
    Then the command exits with 0

  @R11O-04
  Scenario: Keep an OpenAPI 3.1 document unchanged
    Given both Petstore 3.1 documents use petstore-31-base.yaml
    When I run "contractual breaking"
    Then the command exits with 0 and stdout indicates no change, no breaking change or identical documents

  @R11O-05
  Scenario: Report the affected OpenAPI 3.1 contract in JSON
    Given Petstore 3.1 loses an endpoint
    When I run "contractual breaking --format json"
    Then stdout parses as JSON with hasBreaking set to true
    And results is a nonempty array whose first contract is "petstore"

  @R12O-01
  Scenario: Follow circular references in identical documents
    Given the current document and snapshot both use circular-refs-base.yaml
    When I run "contractual breaking" with a ten-second timeout
    Then the command exits with 0 and stdout indicates no change, no breaking change or identical documents

  @R12O-02
  Scenario: Recognize a break in a recursive schema
    Given circular-refs-breaking.yaml replaces circular-refs-base.yaml
    When I run "contractual breaking" with a ten-second timeout
    Then the command exits with 1 and stdout mentions "breaking"

  @R13O-01
  Scenario: Accept an optional parameter
    Given Petstore 3.1 gains an optional offset parameter
    When I run "contractual breaking"
    Then the command exits with 0

  @R13O-02
  Scenario: Reject a newly required parameter
    Given Petstore 3.1 gains a required apiKey parameter
    When I run "contractual breaking"
    Then the command exits with 1 and stdout mentions "breaking"

  @R13O-03
  Scenario: Allow OpenAPI 3.1 metadata edits
    Given Petstore 3.1 has description and summary edits
    When I run "contractual breaking"
    Then the command exits with 0

  @R13O-04
  Scenario: Create a changeset after a metadata edit
    Given Petstore 3.1 has description and summary edits
    When I run "contractual changeset"
    Then the command exits with 0 and stdout mentions "created changeset"

  @R13O-05
  Scenario: Describe a metadata edit in the diff
    Given Petstore 3.1 has description and summary edits
    When I run "contractual diff"
    Then the command exits with 0 and stdout mentions change, patch or description

  @R14O-01
  Scenario: Explain a new path
    Given an endpoint is added to petstore-base.yaml
    When I run "contractual diff --format json"
    Then the command exits with 0
    And the Petstore JSON changes include "path-added" with "new path added" and no "unknown change" in its message

  @R14O-02
  Scenario: Decode path names in messages
    Given an endpoint is removed from petstore-base.yaml
    When I run "contractual diff --format json"
    Then the command exits with 0
    And each Petstore change message present in the JSON omits both "~1" and "~0"

  @R14O-03
  Scenario: Explain an optional parameter
    Given Petstore 3.1 gains an optional offset parameter
    When I run "contractual diff --format json"
    Then the command exits with 0
    And the Petstore JSON changes include "parameter-added" with "optional parameter added" and no "unknown change" in its message

  @R14O-04
  Scenario: Explain a required parameter
    Given Petstore 3.1 gains a required apiKey parameter
    When I run "contractual diff --format json"
    Then the command exits with 0
    And the Petstore JSON changes include "parameter-required-added" with "required parameter added" and no "unknown change" in its message

  @R14O-05
  Scenario: Describe every reported metadata edit
    Given Petstore 3.1 has description and summary edits
    When I run "contractual diff --format json"
    Then the command exits with 0
    And the JSON contains at least one Petstore change and none of its messages contain "unknown change"
