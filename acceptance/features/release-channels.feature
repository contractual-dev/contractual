@acceptance @cli @C21
Feature: Protect consumers when publishers overlap
  Each case uses isolated Git clones and an isolated Verdaccio registry.
  Only the observed provider configuration and permissions are covered.

  @N4
  Scenario Outline: Two publishers race to upload the same name and version
    Given two authorized publishers independently confirm @acme/payments-api@3.0.0 is absent
    And their reviewed packages have <identity>
    When I release both CLI processes and record every upload request and accepted write
    Then exactly one content identity is stored and remains unchanged
    And each publisher verifies the stored version against its own approval
    And <result>
    And neither publisher deletes, overwrites or bumps the contested version

    Examples:
      | identity                               | result                                                       |
      | the same approval and bytes            | both complete after verifying the same package                     |
      | different approved contents            | only the matching approval succeeds and the other reports conflict |
      | different producers with matching data | only the matching producer succeeds and the other reports conflict |

  @N5
  Scenario: A delayed update cannot send consumers back to Payments 3.0.0
    # Missing pause, resumption or channel history makes this case inconclusive.
    Given I independently record every change to Payments latest until both publishers exit
    And I hold the older CLI's submitted 3.0.0 update before Verdaccio accepts it
    When a second CLI finishes publishing Payments 3.1.0 while the older request is pending
    Then an ordinary npm install in a clean consumer selects 3.1.0
    When I release the held request and observe the older publisher resume and finish
    Then the complete registry history shows latest stayed at 3.1.0 from its first selection onward
    And a fresh default install with a new cache selects 3.1.0

  @N5
  Scenario: A beta remains available only by explicit choice
    Given Payments 3.1.0 is the stable default
    When I publish the approved Payments 3.2.0-beta.0 on the beta channel
    Then a clean npm install selecting beta resolves to 3.2.0-beta.0
    And latest remains at 3.1.0 throughout delivery
    And a separate clean default install resolves to 3.1.0

  @N5
  Scenario: The registry has no demonstrated protection for a first beta
    Given the first approved Payments version is 1.0.0-beta.0
    And this registry has no evidence that default installs exclude it and beta installs select it
    When I attempt to publish that first version
    Then publication is blocked before any upload or channel change

  @N5
  Scenario: A registry without a monotonic latest policy cannot promote a stable version
    Given stock Verdaccio serves Payments 3.1.0 as the default
    And a new approval selects Payments 3.2.0
    When I plan and attempt this stable publication
    Then both commands report the missing channel protection
    And neither command submits an upload or a tag change
    And a clean consumer still installs Payments 3.1.0
