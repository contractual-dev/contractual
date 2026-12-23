@regression @cli
Feature: Determine what Contractual can compare in this checkout

  @R16-10
  Scenario: A developer opens a directory outside a configured project
    Given this directory has no contractual.yaml
    When I run "contractual diff"
    Then the command fails and mentions initialization, configuration or a missing file

  @R16-09
  Scenario: Orders has a current document but no release to compare against
    Given the project tracks the original Order schema without a snapshot
    When I run "contractual diff"
    Then the command succeeds and mentions no changes, a first version or a missing snapshot

  @R16-12
  Scenario: A typo in the contract name prevents a comparison
    Given the project tracks the original Order schema without a snapshot
    When I run "contractual diff --contract nonexistent"
    Then the command fails and the output includes "not found" or "nonexistent"

  @R16-13
  Scenario: A reviewer finds a removed search route in the Petstore API
    Given petstore-api at specs/petstore.yaml has lost /pet/findByTags since its 1.0.0 snapshot
    When I run "contractual diff"
    Then the command succeeds and the output names "petstore-api" and mentions "breaking"
