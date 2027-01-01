@acceptance @onboarding
Feature: Connect application code to the schema a team reviews
  A producer can keep its existing exporter or review a small change that makes
  an API or event schema reproducible. Contractual reviews tracked artifacts.

  Rule: Prefer the team's source of truth

    @OB14 @agent
    Scenario: Leave a hand-maintained OpenAPI document alone
      Given Orders maintains "orders.openapi.yaml" directly
      And the document is the input to a client generator
      When I select the document for review
      Then the plan registers it in place with its references
      But it adds neither an exporter nor a new generated copy

    @OB15 @agent
    Scenario Outline: Reuse <command> in <directory>
      Given the repository documents <command> in <directory>
      And it emits <artifact> from <input>
      When I review the proposed generation step
      Then I see the working directory, command, prerequisites, inputs and expected output
      And the existing package manager, tool versions and build entrypoint are preserved
      But no alternative generator is installed

      Examples:
        | directory       | command                 | input                  | artifact                    |
        | apps/orders     | pnpm run export:openapi | NestJS routes          | api/orders.openapi.yaml     |
        | services/refund | python -m refund.export | FastAPI application    | specs/refund.openapi.json   |
        | packages/events | npm run schema:order    | OrderCreated validator | schemas/created.schema.json |

    @OB16 @agent
    Scenario: A schema is available in code but no export command exists
      Given Payments constructs an OpenAPI document at application startup
      And the agent identifies a way to construct it without starting a server
      When I ask for generation assistance
      Then I see a proposed local export command, output path and minimal code diff
      And any new dependency or change to the lockfile is identified separately
      But no build, installation or service startup occurs during planning
      When I authorize a trial of that exact proposal in isolation
      Then I can inspect the resulting paths and operations before accepting any repository edit

    @OB17 @agent
    Scenario: A validator cannot be represented faithfully
      Given an OrderCreated validator contains a custom runtime refinement
      And the proposed JSON Schema exporter omits that constraint
      When I review the trial
      Then I see which constraint was lost and an example value it affects
      And I can keep a reviewed schema or defer this event
      But the generated file is not silently adopted as an equivalent contract

    @OB18 @agent
    Scenario Outline: Defer a trial when the exporter <obstacle>
      Given the only proposed exporter <obstacle>
      When I review preconditions for a trial
      Then the report identifies <next step>
      But the agent does not run the command, invent a schema or request a production secret

      Examples:
        | obstacle                                | next step                             |
        | needs a live production database        | isolate document construction         |
        | depends on a runtime absent from CI     | confirm a reproducible toolchain      |
        | writes outside the approved output tree | choose a project-relative destination |
        | has no supported conversion path        | supply a reviewed contract manually   |

  Rule: A generated output must be reproducible and reviewable from Git

    @OB19 @cli
    Scenario: Adapt an ignored output without exposing the rest of the build
      Given an approved exporter writes "dist/orders.json" and "dist/model/Item.json"
      And Git ignores "dist" including unrelated private files
      When I choose a tracked export under "contracts/orders"
      Then the plan keeps the application code as the editable input
      And the proposed exporter writes that entrypoint and its reference with resolvable paths
      And it shows the exact files to track without a blanket ignore exception
      But it does not register both the build copy and the tracked output

    @OB20 @cli
    Scenario Outline: Reject the trial when the exporter <problem>
      Given I authorized isolated trials of the same exporter at the same revision
      When the exporter <problem>
      Then the result identifies <evidence>
      And the affected contract is blocked from automatic registration
      But no failed trial replaces the last reviewed schema

      Examples:
        | problem                                        | evidence                        |
        | exits successfully without creating its output | the missing expected file       |
        | produces invalid OpenAPI                       | the failing document location   |
        | omits a nested local reference                 | the unresolved path             |
        | changes a timestamp on each run                | the differing bytes and paths   |
        | returns a failure after writing half the files | the exit status and partial set |
        | emits an empty API despite a known POST route  | the missing expected operation  |

    @OB21 @cli
    Scenario: An ephemeral build artifact alone cannot satisfy Git review
      Given the team only wants to upload a generated schema as a CI artifact
      When I request contract review against approved Git revisions
      Then I see why a fresh review checkout cannot read that artifact
      And I can choose a tracked output or defer registration
      But the plan never presents an artifact-only contract as ready for Git review

    @OB65 @agent
    Scenario: Tune the exporter without hiding a contract change
      Given two exports differ only in a generated timestamp
      And I decline to change the API operations
      When the agent proposes disabling the timestamp at its source
      Then I see the exact option change and the paths it affects
      When I approve that adjustment for an isolated trial
      Then two clean runs produce identical entrypoints and references
      And a deliberate removal of a required response property still changes the exported schema
      But no compatibility rule is disabled to make the output appear stable

    @OB66 @agent
    Scenario: Use a reviewed serialization boundary for a JSON Schema event
      Given the producer uses a validator for an internal order and another for the outbound event
      And the outbound event serializes the order date as a string
      When I confirm the outbound event and authorize an isolated trial of its proposed export
      Then the trial validates a serialized OrderCreated sample with a string date
      And rejects a sample missing the required order identifier
      But no internal-only fields are added to the public event
