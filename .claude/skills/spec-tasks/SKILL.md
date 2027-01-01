---
name: spec-tasks
description: Write or revise the ordered task checklist (tasks.md) for the active spec's plan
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
- `plan.md` must exist, and must cover every requirement, constraint and acceptance criterion in `spec.md`.

If either fails, stop and tell me what needs resolving.

## Read first

1. Read `spec.md` and `plan.md` in full.
2. Read `.claude/rules/testing.md`, and any other rules file there that covers the areas the plan changes.
3. Read enough of the code named in the plan to order the tasks and judge their size.

## Write the tasks

Write `tasks.md` in the spec folder from the template `assets/tasks.md`. Replace the template's guidance text. If `tasks.md` already exists, change only what I asked for and what the plan now requires. Keep completed tasks and existing task numbers, and give new tasks the next free number.

### Follow the plan

- Every change, new item and test in the plan must have a task. Do not add work that is not in the plan.
- Ignore the spec's Extension features.
- Each task must reference the acceptance criteria it helps to satisfy, e.g. `T3 (AC2)`. If it satisfies none directly, reference the requirement or constraint that needs it, e.g. `T1 (R6)`. Only the documentation and final check tasks may have no reference.
- If the plan is wrong or incomplete, stop and propose a plan change instead of working around it.

### Size and order

- Each task has one outcome, and can be completed and reviewed by itself.
- Name the files each task changes, and say how to tell that it is done.
- Order the tasks so that each builds on the ones before it, and the code compiles after each one.
- Change shared code before the code that needs it. Existing tests must still pass after each change.
- Connect the feature to the commands that users run last, so that unfinished behaviour is never reachable.

### Tests

- Write tests as their own tasks.
- Where practical, put the task that writes a failing test directly before the task that makes it pass. Mark it `fails until T<n>`.
- A failing test must compile, and must fail on an assertion. If it needs a type or function that does not exist, the test task adds the smallest version that compiles.
- Every `unit` row in the plan's test strategy must be covered by a test task. If existing tests cover it, name them in the task whose change they check.
- Do not write test tasks for `manual` rows. List the plan's manual checks under **Manual checks**, for me to run.

### Finish

End with these tasks, in this order:

1. Update the documentation listed in the plan. Leave this out if there is none.
2. Run `make lint` and `make test`.

## Check the tasks

Before showing them to me, check that:

- every acceptance criterion has a task or a manual check
- every change, new item, unit test and manual check in the plan is included
- every task traces back to the plan; remove any that does not
- every `fails until T<n>` names a later task that makes the test pass

## Hand over

Summarise the order of the tasks, and list any criteria that are only checked manually. Stop for review, and tell me the next step is `/clear`, then `/spec-implement`; the spec documents hold everything it needs.

## Limits

- Do not write code. Do not commit.
- When finished, return to the folder you started in. Stay on the current branch.