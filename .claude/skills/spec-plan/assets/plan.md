
# Plan: <Feature name>

Spec: ./spec.md

## Approach

How the solution works, in a few short paragraphs. Say what is reused and what changes.

## Requirement mapping

Every requirement and constraint in the spec. Name the existing or new code that covers each one.

| Requirement / constraint | Covered by |
|--------------------------|------------|
| R1                       |            |
| C1                       |            |

## Changes to existing code

Every package that changes. Under "Also used by", name anything else that depends on the changed code, and how its behaviour is kept the same.

| Package or file | Change | Needed by | Also used by |
|-----------------|--------|-----------|--------------|
|                 |        | R1        |              |

## New code

Every new package, type, interface or dependency. Mark a third-party dependency as `approved by owner`.

| New item | Needed by | Why existing code is not enough |
|----------|-----------|---------------------------------|
|          | R1        |                                 |

## Interfaces / data changes

Changes to interfaces, stored data, the protocol, or user-facing file formats. Mark a protocol or file format change as `approved by owner`.

- ...

## Test strategy

Every acceptance criterion in the spec. The type is `unit` or `manual`. If only part of a criterion can be automated, give it one row of each type.

| Acceptance criterion | Type | Location, or manual check number |
|----------------------|------|----------------------------------|
| AC1                  | unit |                                  |
| AC2                  | manual | M1                             |

### Manual checks

Only for criteria that cannot be tested without Docker or a real terminal.

- M1 (AC2)
    - Why manual: ...
    - Steps: ...
    - Expected: ...

## Documentation to update

Statements in `CLAUDE.md`, `.claude/rules/` or `README.md` that this change makes wrong.

- ...

## Risks

- ...

## Alternatives considered

- <Alternative>: why it was rejected
