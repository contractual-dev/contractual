@acceptance @integration @guided-review
Feature: Help a pull request author act on contract feedback
  A review is updated in place. A change in version intent cannot remove a finding.
  The report links each claim to the revision where it was observed.

  Rule: Lead with the strongest supported finding

    Scenario: Explain a demonstrated break and show the smallest repair
      Given POST /orders now permits a 201 JSON body without items
      When Contractual comments on the pull request
      Then one caution names the operation, response and missing field before the summary
      And the repair links to the reviewed schema line
      And the example shows which revision accepted it and which rejected it
      And the summary separates PR compatibility, the cumulative bump and changeset coverage
      But a consumer declaration does not imply an observed runtime failure

    Scenario Outline: Withhold unsupported claims when <condition>
      Given <condition>
      When Contractual prepares the review
      Then the comment describes only the observed change
      But it does not show a counterexample or say that the response can omit items

      Examples:
        | condition                                          |
        | the CLI reports a structural removal only           |
        | the CLI predates structured evidence                |
        | the purported example contains untrusted text       |
        | the evidence belongs to a different response        |

  Rule: Keep the same comment accurate as the review changes

    Scenario: A major changeset cannot repair compatibility
      Given a breaking change to Orders with no changeset
      When the author adds a major changeset
      Then the comment shows covered intent and the compatibility failure together
      When the author restores items and keeps an additive route
      Then the same comment shows a passing check without the old example

    Scenario: Distinguish an earlier break from a compatible pull request
      Given the target branch already contains an uncovered breaking change
      When the current pull request adds a compatible route
      Then the warning attributes the outstanding bump to changes since approval
      But it does not label the current pull request as breaking

    Scenario: An unavailable baseline cannot produce a green review
      Given the approved comparison could not be completed
      When Contractual updates the comment
      Then it shows incomplete evidence and a recovery step instead of a passing result
