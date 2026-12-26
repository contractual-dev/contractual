@acceptance @cli
Feature: Preview and deliver the files a consumer can actually use
  The two-package publication, Payments archive inspection and conditional handoff
  share one isolated J4 journey. Whichever checkpoint runs first starts the journey.
  Publish both packages once and install them together once in a clean Checkout.
  Each checkpoint can run alone or in any order using the same evidence within a run.
  Report each unavailable checkpoint separately. A successful publication alone
  does not verify the archive inspection or handoff.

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

  @C17
  Scenario: Trace a missing source file during offline export
    Given Payments openapi.yaml references components/Money.yaml which references ../common/Currency.yaml
    And common/Currency.yaml is missing from the workspace
    And neither Node nor npm is available to the native CLI
    When I run contractual package export for Payments
    Then export fails with the reference chain from openapi.yaml through components/Money.yaml to common/Currency.yaml
    And export makes no registry request and leaves the source and Git refs unchanged

  @N2
  Scenario: Reject an npm file selection that omits a required schema
    Given a valid Git approval for @acme/payments-api@2.4.0 at registry A with all referenced files present
    And the approved npm files selection excludes only the required common/Currency.yaml
    And the publisher is authenticated with write access to A and the version is absent
    When I run contractual release publish for that Payments approval
    Then publication fails because the npm files selection omits common/Currency.yaml
    And the registry receives no upload request
    And the registry has no new package version

  @J4 @N2
  Scenario: Inspect the Payments archive from the two-package J4 journey
    Given the isolated J4 journey provides the publication and installation evidence for Payments and Orders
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

  @H1 @J4
  Scenario: Transfer the verified archive between isolated local workspaces
    Given a real local handoff is available or this checkpoint remains unverified pending hosted qualification
    And the isolated J4 journey provides the verified Payments archive for transfer
    When the receiving workspace checks the transferred file against the original approval
    Then the intact file is accepted with exactly the verified bytes
    And an absent or altered copy cannot be used for an attachment
    And the handoff causes no further registry upload
