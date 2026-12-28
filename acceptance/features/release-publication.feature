@acceptance @cli @J4
Feature: Publish only the approved work to the reviewed npm registry
  Acme uses isolated Git and Verdaccio. The CLI uses native npm when available.
  GitHub delivery is off. Registry requests and accepted writes are observed separately.

  # J4, N2 and the conditional handoff share one isolated publication and install.
  # Any checkpoint can start the journey alone, regardless of selection or execution order.
  @C19 @C20 @C21 @G4
  Scenario: Checkout installs the two packages Acme reviewed together
    Given the reviewed setup commit on the authorized branch approves these first npm publications at A
      | package            | version | origin                              |
      | @acme/payments-api | 2.4.0   | existing Git version with npm added |
      | @acme/orders-api   | 1.8.2   | explicit starting version           |
    And the complete approved inputs match and neither member has unresolved changesets
    And Payments includes a mapped docs/usage.md and a LICENSE
    And one group tag named by the release ID points to that full commit
    And the bare remote retains older per-contract tags
    And both versions are absent and no local export is available
    When I inspect the release and run "contractual release plan" with read access alone
    Then the inspection identifies both members at the approved commit
    And the plan identifies two pending uploads at A without any writes
    When I run "contractual release publish" for the same ID with publication access
    Then the CLI verifies the exact group tag before any upload
    And npm packs each approved package and uploads its verified archive exactly once to A
    And I retain the packed, submitted and independently downloaded Payments bytes for N2
    And the CLI verifies both exact versions from A before reporting completion
    And the original versions and all Git refs remain unchanged
    When Checkout installs both exact versions with npm using read access alone and an empty cache without Contractual
    Then Orders matches the approved Git files byte for byte and resolves offline
    And Checkout can use Orders alongside the separately versioned Payments package

  @C21
  Scenario: A publication runner lacks npm
    Given the approved Payments package needs its first upload to A
    And the publisher has valid access but no npm executable
    When I run "contractual release publish" for that approval
    Then the CLI reports the missing npm requirement and leaves delivery incomplete
    And there is no upload attempt or change to the approved files

  @C20 @C21
  Scenario: Find missed approvals by default and select one on request
    Given tagging is disabled and the authorized branch contains three tagless approvals at A
      | approval | package             | version | registry evidence |
      | R1       | @acme/payments-api  | 3.0.0   | absent            |
      | R2       | @acme/inventory-api | 1.1.0   | absent            |
      | R3       | @acme/orders-api    | 1.8.3   | verified match    |
    And Inventory is a JSON Schema with nested references from schema.json through Stock.json to Count.json
    When I run "contractual release plan" with no selection and again for R1
    Then the first plan shows work for R1 and R2 only and the second shows R1 only
    And both plans leave the repository, tags and registry unchanged
    When I run "contractual release publish" without a selection
    Then the only uploads are the approved Payments and Inventory versions, once each
    And both are verified, Orders is untouched and no tags are created
    And a fresh default plan succeeds with no outstanding work
    When Checkout installs @acme/inventory-api@1.1.0 with npm in a clean workspace with an empty cache
    Then the installed JSON Schema and both referenced files match the original R2 Git bytes
    And schema.json resolves through components/Stock.json to common/Count.json offline without Contractual

  @C20 @C21 @N3
  Scenario: Reporting cannot confirm whether an approved version exists
    Given Payments is restricted and exists at A under a reviewed approval
    And A denies Reporting access to that package even though another account can read it
    When Reporting plans and attempts delivery with its own credentials
    Then the plan leaves the approval unresolved and publication reports the access problem
    And there is no upload, credential fallback or disclosure of restricted contents

  @C20 @C21 @N3
  Scenario: A saved plan cannot redirect a retry to another registry
    Given a read-only plan confirms that the approved restricted Payments version is absent at A
    And I have native publication access to A and a separate GitHub credential
    And npm now routes the package's scope to B instead of the reviewed upload endpoint at A
    When I run "contractual release publish" with the old plan still available
    Then the CLI reports a destination mismatch before sending an upload anywhere
    And B receives no credential for A and there is no public registry fallback
    When I restore the route to A and retry
    Then the CLI checks the exact version at A again and delivers it only there
    And neither third-party registry receives a GitHub credential
    And no secrets appear in Git, the package, reports or logs

  @C21 @N3
  Scenario: Read access alone cannot publish to a restricted registry
    Given the approved Payments version is absent from A
    And A lets the selected identity read the package scope but rejects its uploads
    When I run "contractual release publish" for the approval
    Then the registry rejects the write and the CLI reports missing publication access
    And there is no retry as another identity, permission change or accepted upload

  @C21 @N3
  Scenario: A private manifest prohibits npm publication
    Given the reviewed Payments package has "private" set to true
    When I attempt to publish Payments to A with valid registry write access
    Then the CLI identifies the publication restriction and sends no upload
