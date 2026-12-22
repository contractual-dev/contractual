@cli
Feature: Preview and deliver the files a consumer can actually use

  @C17
  Scenario: Preview an uncommitted Payments edit
    Given Payments has an npm manifest and an uncommitted edit to components/Money.yaml
    And neither Node nor npm is available to the native CLI
    When I run contractual package export for Payments
    Then the exported directory contains the edited Money bytes and openapi.yaml at its root
    And the entrypoint resolves offline with its nested dependencies
    And contractual.json and the README identify a local preview without an approved SHA or release ID
    And the source tree outside the export destination and Git refs are unchanged
    And no permanent dist directory, watcher or registry write is created

  @N2
  Scenario: Native selection leaves Currency out
    Given an otherwise valid Payments package with an explicit npm files selection omitting common/Currency.yaml
    When I request packaging for publication through the CLI
    Then the command fails before any upload request
    And the registry has no new package version

  @J4 @N2
  Scenario: Inspect the Payments archive from the two-package J4 journey
    Given the J4 run "Checkout installs the two packages Acme reviewed together" provides its archive and installation evidence
    And Payments includes a mapped usage guide and a license
    And Checkout has package read access only, with no access to the producer repository
    When I inspect @acme/payments-api@2.4.0 from that run without another publication or installation
    Then the npm pack archive, the submitted bytes and the downloaded archive are identical
    And independent registry integrity verification succeeds for the complete archive
    And the Payments package contains exactly these files
      | path                    | independent check                                        |
      | openapi.yaml            | original entrypoint bytes at the approved commit          |
      | components/Money.yaml   | original bytes and reference to ../common/Currency.yaml   |
      | common/Currency.yaml    | original bytes at the approved commit                     |
      | docs/usage.md           | original bytes of the approved Markdown source            |
      | LICENSE                 | original bytes of the approved license                    |
      | contractual.json        | approved identity, version, type, entrypoint and origin   |
      | package.json            | scoped npm name, exact version and approved metadata      |
      | README.md               | independently expected guide derived from the manifest    |
    And contractual.json has the approved file inventory, independently verified file hashes and reviewed digest
    And its provenance matches the producer, contract path, full approval commit and release ID in Git
    And contractual.json has no distribution field
    And the npm contractual marker has exactly formatVersion, type, contract and entrypoint matching contractual.json
    And both format versions are the string "0.1.0" independently of the package version "2.4.0"
    And an independent reader resolves every installed Payments reference offline without Contractual
    And the completed publisher has cleaned up its temporary staging files

  @N6
  Scenario Outline: Block a substituted input before it can reach a consumer
    Given the approved Payments files and a separate unapproved sentinel file
    And the real packaging attempt encounters "<substitution>"
    When publication checks the staged contents and packed archive
    Then no unapproved bytes reach a registry or download
    And the CLI reports the mismatch or unsafe path
    And the sentinel and approved files are unchanged and temporary staging is cleaned up
    Examples:
      | substitution                                   |
      | a changed mapped guide in staging              |
      | a required schema link outside the approved tree |
      | a substituted generated README in the archive |

  # This checkpoint shares the J4 execution. If the real handoff needs GitHub,
  # leave it unverified until hosted qualification. Never substitute a simulated run.
  @H1 @J4
  Scenario: Transfer the verified archive between isolated local workspaces
    Given the J4 run exposes a real local handoff for the verified Payments archive
    When the receiving workspace checks the transferred file against the original approval
    Then the intact file is accepted with exactly the verified bytes
    And an absent or altered copy cannot be used for an attachment
    And the handoff causes no further registry upload
