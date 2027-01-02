@acceptance @integration
Feature: Review exactly which contract files will travel together
  The input is a set of named documents, original bytes and metadata in memory.

  @I3
  Scenario: A second-level dependency falls outside the selected files
    Given Payments has a root openapi.yaml referring to components/Money.yaml
    And Money refers to ../common/Currency.yaml inside the contract
    And all three documents are available
    When the npm files selection includes the entrypoint and Money alone
    Then selection fails with the complete path from openapi.yaml through components/Money.yaml to common/Currency.yaml
    And the missing file is not silently added

  @I3
  Scenario: Only selected data belongs in a contract package
    Given the Payments schema needs Money and Currency
    And an explicit mapping sends guides/payments.md to docs/usage.md
    And the author includes a supported LICENSE
    When the package contents are selected
    Then the payload includes the original schema closure, mapped Markdown and license
    And the selection accounts for each exclusion
      | excluded material                          | reason                         |
      | unrelated source and test files             | outside the reviewed payload   |
      | .npmrc and credentials                      | private configuration          |
      | scripts, executable hooks and dependencies  | data-only distribution         |
      | version.json, changesets and release record | producer state                 |
      | changelog and changes.json                  | release history                |
      | standalone checksum files                   | integrity is in the manifest   |

  @I3
  Scenario Outline: Reject a supporting file mapping that cannot be shipped
    Given a valid contract with a requested additional mapping
    When the author maps "<source>" to "<destination>"
    Then the mapping is rejected for "<reason>"
    Examples:
      | source           | destination      | reason                         |
      | notes.txt        | docs/notes.md    | only Markdown can be mapped     |
      | notes.md         | ../notes.md      | destination escapes the package |

  @N1
  Scenario: Resolve a standard identifier entirely from packaged JSON Schema documents
    Given Inventory has schema.json and nested item and price schemas
    And the item schema's identifier establishes the base for its relative price reference
    And all referenced identifiers resolve to supplied documents by the schema dialect
    When Inventory is checked for offline use
    Then both references resolve to their expected documents
    And their relative paths and original bytes are preserved

  @N1
  Scenario Outline: A reference cannot be satisfied from the package
    Given the Inventory entrypoint refers to a nested item schema
    When the item's price reference "<problem>"
    Then validation fails at the item reference and identifies the unresolved target
    Examples:
      | problem                                         |
      | requires a private URI mapping                   |
      | needs a remote document absent from the package |
      | escapes the package root                        |

  @N1
  Scenario Outline: The reviewed digest distinguishes content from presentation
    Given an independent reference calculation over reviewed Inventory inputs
    And the calculation uses RFC 8785 for metadata and exact bytes for selected files
    When only "<input>" changes
    Then the single reviewed digest is "<relationship>" compared with the original
    And it agrees with the independently calculated digest of the changed inputs
    Examples:
      | input                                            | relationship |
      | contract identity                                | different    |
      | contract version                                 | different    |
      | schema type                                      | different    |
      | entrypoint selection                             | different    |
      | a nested schema path                             | different    |
      | a schema line ending                             | different    |
      | one byte of mapped Markdown                      | different    |
      | one byte of the license                          | different    |
      | an approved native metadata value                | different    |
      | metadata indentation and object key order         | unchanged    |
      | absolute workspace location and local timestamps | unchanged    |
      | later assignment of approval SHA and release ID  | unchanged    |

  @I3
  Scenario: Generated documentation is reproducible
    Given two copies of the same contract manifest from different workspaces
    When the README is generated for each copy
    Then both results match the independently reviewed README byte for byte
    And the text explains how to open the entrypoint with its referenced files without Contractual
