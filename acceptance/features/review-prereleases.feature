@acceptance @cli @J3 @C13 @C14 @C15
Feature: Keep beta work separate from stable work

  Scenario: Enter and leave beta on one branch
    Given separate checkouts of Acme's stable and beta branches
    And Payments and Orders have pending changes on the beta branch
    And I monitor registry writes during this journey
    When I use "contractual pre enter" to enter beta on that branch
    Then the warning names both Payments and Orders
    And their pending changesets are preserved
    When I run "contractual pre status" in a fresh process in each checkout
    Then the beta checkout reports project-wide beta mode and the stable checkout reports stable mode
    And neither status check changes files or refs
    When I apply the pending changesets on the beta branch
    Then the first proposal records prerelease versions of both Payments and Orders
    When I prepare a stable Orders patch in the other checkout
    Then the stable proposal has no beta suffix and the beta proposal is unchanged
    When I run "contractual pre exit" in the beta checkout and complete the ordinary versioning steps
    Then a fresh status check confirms the project has left beta mode
    And the other checkout is unchanged
    And no step published a package or changed a registry channel
