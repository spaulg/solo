---
name: spec-implement
description: Implement tasks from the active spec's tasks.md
argument-hint: "[spec id] [task id]"
disable-model-invocation: true
allowed-tools: Bash(git branch:*), Bash(ls:*), Bash(make lint:*), Bash(make test:*), Read, Write, Edit, Grep, Glob
---
Current branch: !`git branch --show-current`
Existing specs: !`ls -1 docs/specs`
Arguments: $ARGUMENTS

## Resolve the active spec

1. If the arguments start with a spec id (e.g. `002`), use the folder `docs/specs/<id>-*/`.
2. Otherwise, if the current branch matches `spec/NNN-name`, use `docs/specs/NNN-name/`.
3. Otherwise, list specs (ignoring folders starting with `_`) whose Status is not `Implemented` and ask me which one. Do not guess.

A task id (e.g. `T3`) or range (e.g. `T3-T8`) may follow the spec id or appear alone. State the resolved spec and task scope before continuing.

## Preconditions

`spec.md` must be `Approved`, and `plan.md` and `tasks.md` must exist. Otherwise stop and tell me.

## Implement

Read `spec.md`, `plan.md`, and `tasks.md` in full first, and the `.claude/rules/` files that cover the code you will change. Skip any that are already in this conversation and have not changed since.

- Work through unchecked tasks in order, or only the given task or range.
- Tick each task (`- [x]`) in `tasks.md` once it is done and its tests pass.
- Only write tests when explicitly instructed to do so for the task
- While working, test only the packages you changed, e.g. `make test TEST_FLAGS=./internal/pkg/host/app/wms/...`. Run `make lint` and the full `make test` once, before reporting the requested tasks complete. Report failures faithfully.
- If the implementation needs to diverge from the spec or plan, stop and propose an update to those documents. Do not drift silently.
- Do not implement behaviour that is not in the spec.

## Completion

When all tasks are ticked:

1. Walk through each acceptance criterion and name the test(s) that verify it or, for a `manual` criterion, its check under **Manual checks** in `tasks.md`.
2. If every AC is verified, set `Status: Implemented` in `spec.md`. Only I can confirm a manual check: if any are unconfirmed, leave the status as it is and list them for me to run.
3. Summarise what changed.
4. Tell me that, once merged, I can archive the spec by moving its folder to `docs/specs/_archive/` (`/spec` lists that folder, so its number isn't reused).

## Limits

- Do not commit. Leave your changes uncommitted in the working tree.
- When finished, return to the folder you started in. Stay on the current branch.
