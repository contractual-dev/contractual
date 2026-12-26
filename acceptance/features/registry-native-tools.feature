@acceptance @cli
Feature: Use a contract directly with npm
  These checks use native tools in isolated Acme workspaces.

  @J4
  Scenario: Open a live local edit through an npm link
    Given Payments has a dedicated npm manifest and openapi.yaml at its root
    When Checkout links that directory with npm and the developer edits the Payments entrypoint
    Then the linked root entrypoint exposes the current edits and resolves the original nested references
    And no export, watcher or Contractual dependency store is required

  @J5
  Scenario: The application's native manifest and lockfile control dependency resolution
    Given Checkout uses npm to pin @acme/payments-api at 2.4.0 from registry A
    And A also offers Payments 3.0.0
    When Checkout performs a clean locked install with npm
    Then the resolved version is 2.4.0
    When Checkout explicitly updates to 3.0.0 and subsequently removes Payments using npm
    Then the native dependency and lockfile reflect each requested change
    And no Contractual lockfile or install step is involved

  @J5
  Scenario: Read one version without adding a dependency
    Given Reporting can download @acme/payments-api at 2.4.0 from registry A
    When Reporting downloads that exact archive with npm
    Then its root entrypoint and references can be opened together offline
    And the application's manifest and lockfile are unchanged
