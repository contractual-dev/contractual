@acceptance @integration
Feature: Decide what remains to deliver from the available evidence
  All approvals, package contents, permissions and provider observations are values in memory.
  These checks examine decisions without contacting Git, a registry or GitHub.

  @I4 @C20 @C21
  Scenario Outline: Decide whether Acme may upload Payments 3.0.0
    Given Payments 3.0.0 has a valid approval, matching inputs and the reviewed destination
    And the evidence for that exact version is <evidence>
    When I calculate the remaining delivery work
    Then the decision is to <decision>
    And the number of intended uploads is <uploads>

    Examples:
      | evidence                                       | decision                                     | uploads |
      | confirmed absence with sufficient access       | upload and verify the exact delivered version | 1       |
      | verified matching producer and contents        | skip the already verified package             | 0       |
      | a different producer                           | block the conflicting identity                | 0       |
      | the same producer with different contents      | block the conflicting content                 | 0       |
      | denied access                                  | report denial without changing identity       | 0       |
      | a missing response that could mask denial      | leave delivery unresolved                     | 0       |
      | an incomplete read                             | leave delivery unresolved                     | 0       |
      | a timeout after submitting the upload          | recheck before deciding whether to upload     | 0       |

  @I4 @C21
  Scenario Outline: An approval cannot be reused for an unreviewed package
    Given the reviewed approval names Acme's Payments 3.0.0 for registry A
    And that version is confirmed absent there
    When the proposed delivery differs from the approval in <field>
    Then I reject the mismatch before requesting an upload

    Examples:
      | field                   |
      | producer repository     |
      | selected contract       |
      | scoped package name     |
      | contract version        |
      | complete payload digest |

  @I4 @C21
  Scenario Outline: Retry only a temporary failure within the retry limit
    Given a pending verification of Orders 1.8.3 encounters <problem>
    When I decide whether to repeat that verification
    Then I <decision>
    And no upload is requested

    Examples:
      | problem                                    | decision                                      |
      | a temporary failure with retries remaining | request another check                         |
      | a rate limit with retries remaining        | defer the next check                          |
      | a temporary failure at the retry limit     | stop with an unresolved outcome               |
      | permanent authorization failure            | report the failure immediately                |

  # N5 checks the actual registry behavior through the CLI.
  @I4 @C21
  Scenario: A first beta requires evidence for the chosen destination
    Given Payments 1.0.0-beta.0 is the first approved version for a registry
    And this registry has demonstrated that a default install excludes the beta
    And explicit selection of the beta channel resolves to that version
    When I evaluate delivery after authorized confirmation of absence
    Then the intended upload uses the beta channel and leaves latest untouched

  @N8
  Scenario: A partial registry delivery still permits authorized downloads
    Given Payments is verified in the registry and Orders failed to upload
    And GitHub Releases are enabled and both verified archives are permitted for the release audience
    When I decide how to finish the release
    Then I select the exact verified npm archives for both contracts without repacking
    And only Orders remains outstanding for registry delivery
    And the overall result stays incomplete

  @N8
  Scenario Outline: Separate required GitHub work from optional downloads
    Given every required npm version is verified and the GitHub Release is enabled
    And <event>
    When I calculate the remaining work for that same approval
    Then <result>
    And no npm upload is requested

    Examples:
      | event                                       | result                                                        |
      | the required announcement failed            | the release remains incomplete until the announcement succeeds |
      | the existing release's notes update failed  | only a notes update on that release remains required           |
      | an eligible attachment transfer failed      | delivery succeeds with a warning and no automatic retry        |
      | an existing attachment conflicts in content | delivery is blocked without replacing the attachment          |
      | a prohibited disclosure was attempted       | delivery is blocked and the prohibited transfer cannot proceed |

  @N8
  Scenario Outline: Registry access grants no additional download rights
    Given a contract has <policy> and the GitHub audience is <audience>
    When I select permitted distribution destinations
    Then I request <distribution>
    And I omit sensitive details from any audience without confirmed access

    Examples:
      | policy                                      | audience      | distribution                                |
      | a manifest marked private                   | authorized    | neither an npm upload nor an attachment     |
      | Git-only approval                           | authorized    | neither an npm upload nor an attachment     |
      | restricted npm publication with write access | broader       | only the authorized registry delivery       |
      | restricted npm publication with write access | unknown       | only the authorized registry delivery       |

  # W7 owns the GitHub notes and links shown to authorized readers.
