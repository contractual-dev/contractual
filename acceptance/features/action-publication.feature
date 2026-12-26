@acceptance @integration
Feature: Report publication outcomes and follow up with authorized readers
  Supply all observations in memory. Reuse the recorded shape of T1 and T2 outcomes.
  These checks observe instructions and rendered reports without repeating a publication.

  @W6
  Scenario Outline: Expose compatible workflow outputs and auditable evidence
    Given a "<mode>" result for a known repository, run and attempt with an exact source revision
    When the Action prepares the permitted summary and JSON report
    Then report-version and report-path identify the versioned report and source-sha is the full revision examined
    And the report identifies the mode, repository, run, attempt and applicable comparison or approval revisions
    And it retains applicable findings, source locations, errors, authorized links and per-contract results
    And it preserves the existing output names "<outputs>" where applicable
    Examples:
      | mode     | outputs                                                        |
      | pr-check | has-changes, has-breaking, has-pr-breaking, changeset-created  |
      | release  | version-pr-url, release-id, release-created                    |
      | publish  | publish-status, published, published-packages                 |

  @W6
  Scenario Outline: Distinguish completed delivery from a new upload
    Given Payments is @acme/payments-api at 3.0.0 and Orders is @acme/orders-api at 1.8.3
    And required GitHub operations succeed
    When the registry job reports "<evidence>"
    Then publish-status is "<status>" and published is "<uploaded>" and the workflow "<outcome>"
    And published-packages is a JSON array of exact name and version pairs for "<members>" only
    And the report separates existing matches, unresolved members, optional downloads and feedback
    Examples:
      | evidence                                            | status   | uploaded | outcome  | members               |
      | new verified Payments and a timeout for Orders      | partial  | true     | fails    | Payments              |
      | existing Payments and a new verified Orders upload  | complete | true     | succeeds | Orders                |
      | both exact versions already verified                | complete | false    | succeeds | neither, empty array  |

  @W6
  Scenario: The second job runs even after partial delivery
    Given the authorized Publish workflow has a registry job and a GitHub finalization job
    When the registry job reports the partial result for Payments and Orders
    Then only the registry job is granted package write authority
    And the finalization job is still requested with only permissions for enabled GitHub features
    And finalization must verify the source approval and archive identity before attaching bytes

  @W6
  Scenario Outline: Do not trust a bad job handoff
    Given the registry job's evidence is "<condition>"
    When finalization evaluates a proposed attachment
    Then it cannot claim a verified upload or attach the file from this evidence
    Examples:
      | condition                                   |
      | missing report                              |
      | stale report for a previous attempt          |
      | report naming a different approval          |
      | transferred archive with conflicting bytes  |

  @W7
  Scenario: Announce a partially delivered release and refresh it in place
    Given the GitHub Release is enabled and N8 identifies Payments as verified and Orders as unresolved
    And both archives have passed verification for the same authorized audience
    When finalization prepares the GitHub Release
    Then it requests one published announcement declining the repository-wide Latest designation
    And its notes distinguish registry status from the availability of each exact verified npm archive
    And no Git-only archive, loose schema or repacked bundle is offered
    When recovery confirms both deliveries after a maintainer edits the title, notes and Latest choice
    Then only generated status is refreshed on the same release URL
    And the title, human edits and maintainer's Latest choice are preserved

  @W7
  Scenario Outline: Explain a missing optional attachment only where permitted
    Given a released archive is missing and the audience may read its status
    When the Action prepares notes with "<evidence>"
    Then the proposed notes "<result>"
    Examples:
      | evidence                                         | result                                             |
      | immutable release and no verified registry link   | retain the missing-download note without a link    |
      | verified registry link safe for this audience     | offer the verified alternative                     |
      | registry link with an unknown audience            | withhold that link                                 |
      | a mutable release later gains a verified download | update the note only after verification            |

  @W7
  Scenario: Follow up only on verified contracts and accessible originating comments
    Given the approval retains two Payments PRs and their landed commits
    And only one original check comment is accessible and Orders is unresolved
    When finalization receives verified Payments 3.0.0 twice
    Then it requests an in-place update of the accessible Payments comment without duplicate notices
    And it preserves the original check and adds the exact version and permitted version PR, package and release links
    And it requests no inaccessible update, unverified Orders notice or restricted disclosure
    And a denied comment update is reported separately from package delivery

  @W8
  Scenario Outline: Separate GitHub inventory from registry access
    Given the supplied permissions allow "<grant>"
    When the Action interprets the available package evidence
    Then it reports "<effect>" without changing identity or visibility
    Examples:
      | grant                                         | effect                                                    |
      | inventory listing only                        | candidate names alone cannot verify a package             |
      | package read without inventory                | direct lookup remains possible for a known version        |
      | package read but a rejected upload             | publication lacks write access and remains incomplete     |

  @W8
  Scenario: Route credentials only to the selected service
    Given an explicit GitHub API credential and an existing GitHub CLI session
    When selecting credentials for inventory and package access
    Then GitHub inventory prefers the explicit credential and uses the session only when the credential is absent
    And package reads require their own host-scoped npm access
    And the repository token is the default only for eligible GitHub Packages writes associated with this repository
    And a third-party registry receives no GitHub token
    And credentials appear in none of the proposed files, archives, reports, logs or comments
