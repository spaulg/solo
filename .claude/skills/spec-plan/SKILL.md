---
name: spec-plan
description: Write or revise a technical plan (plan.md) for the active, approved spec
argument-hint: "[spec id] [what to change]"
disable-model-invocation: true
allowed-tools: Bash(git branch:*), Bash(ls:*), Read, Write, Edit, Grep, Glob
---
Current branch: !`git branch --show-current`
Existing specs: !`ls -1 docs/specs`
Arguments: $ARGUMENTS

"Owner" means me, the person running this skill.

## Resolve the active spec

1. If the arguments start with a spec id (e.g. `002`), use the folder `docs/specs/<id>-*/`.
2. Otherwise, if the current branch matches `spec/NNN-name`, use `docs/specs/NNN-name/`.
3. Otherwise, list specs (ignoring folders starting with `_`) whose Status is not `Implemented` and ask me which one. Do not guess.

State which spec you resolved before continuing.

## Preconditions

- `spec.md` must have `Status: Approved`.
- `spec.md` must contain no `[NEEDS CLARIFICATION]` markers.

If either fails, stop and tell me what needs resolving.

## Read first

1. Read `spec.md` in full.
2. Read `architecture.md`, `go-style.md` and `testing.md` in `.claude/rules/`, and any other rules file there that covers the areas you will change. They do not all load by themselves.
3. Read the code you will change, its callers and its existing tests.

## Write the plan

Write `plan.md` in the spec folder from the template `assets/plan.md`. If `plan.md` already exists, change only what I asked for and what the spec now requires. If `tasks.md` exists, tell me what is now out of date, but do not edit it.

### Follow the spec

- Every requirement and every constraint must appear in the requirement mapping.
- Constraints set by the owner are instructions. Follow them as written, and name the existing code that each one refers to.
- If the code shows that an assumption is wrong, stop and tell me.
- Ignore Extension features. Do not plan for them, or leave hooks for them.
- If planning reveals a problem with the spec, or a constraint cannot be met, stop and propose a spec change instead of working around it.

### Keep the change small

- Choose the smallest change that meets the requirements. Follow existing patterns, naming and package structure.
- Extend existing code before adding new code. Add an abstraction, option or setting only if a requirement needs it now.
- Do not include unrelated refactoring or clean-up. If something must be refactored first, say which requirement needs it.
- For each new package, type, interface or dependency, name the requirement that needs it and say why existing code is not enough.
- Ask me before planning a new third-party dependency, a protocol change, or a change to a user-facing file format.
- For shared code, say what else uses it and how that behaviour is kept the same.

### Plan the tests

- Every acceptance criterion must appear in the test strategy.
- Prefer a unit test. Use `manual` only if a criterion cannot be tested without Docker or a real terminal. Say why, and give the steps and the expected result.
- If part of a `manual` criterion can be tested automatically, plan that test as well.
- Do not plan new test infrastructure without asking me.

### Finish the picture

- Note the alternatives you considered and why you rejected them.
- List any statements in `CLAUDE.md`, `.claude/rules/` or `README.md` that this change will make wrong.
- If a section has nothing to list, write `None.`

## Check the plan

Before showing it to me, check that:

- every requirement, constraint and acceptance criterion is covered
- every planned change traces back to a requirement or constraint; remove any that does not
- the plan follows the rules files, including the allowed dependencies between layers
- the files, types and functions it says already exist do exist

## Hand over

Summarise the approach, and list the new code, the `manual` criteria and the risks. Stop for review, and tell me the next step is `/spec-tasks`.

## Limits

- Do not write tasks or code. Do not commit.
- When finished, return to the folder you started in. Stay on the current branch.
