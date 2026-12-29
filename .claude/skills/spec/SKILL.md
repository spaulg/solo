---
name: spec
description: Create or revise a feature spec in docs/specs/ on a matching spec/ branch
argument-hint: <feature description> | revise [what to change]
disable-model-invocation: true
allowed-tools: Bash(git branch:*), Bash(git status:*), Bash(git switch:*), Bash(ls:*), Read, Write, Edit, Grep, Glob
---
Request: $ARGUMENTS

Current branch: !`git branch --show-current`
Working tree: !`git status --short`
Existing specs: !`ls -1 docs/specs`
Archived specs (names only; their contents are not readable): !`ls -1 docs/specs/_archive`

"Owner" means me, the person running this skill.

## Choose the mode

- If the request starts with `revise`, follow **Revise a spec**.
- Otherwise, follow **Create a spec**.

Bug fixes, dependency bumps and pure refactors don't need a spec. If the request is one of those, say so and stop.

## Create a spec

### 1. Check the repository

- If the working tree has changes, stop and notify me.
- If the current branch is not `main`, stop, notify me, and ask whether I still want to proceed.

### 2. Agree the scope

Read the codebase and README only as far as needed to understand current behaviour. Then, before creating a branch or file, show me:

- the behaviours you will include, one line each
- what the request rules out
- the constraints you found
- your questions

Wait for my answers. If I leave a question unanswered, carry it into the spec as an open question.

### 3. Create the branch

Choose the next spec number: the highest `NNN` among the existing and archived specs, plus one, zero-padded to 3 digits (start at 001). Choose a short kebab-case name (2–4 words). Run `git switch -c spec/NNN-name`.

### 4. Write the spec

Create `docs/specs/NNN-name/spec.md` from the template `assets/spec.md`, following **Writing rules**. Replace the template's guidance text. Leave `Status: Draft`.

### 5. Check the spec

Before showing it to me, remove or fix anything that breaks the writing rules. If there are more than 10 requirements, propose how to split the feature.

### 6. Hand over

Summarise the spec. List the assumptions so that I can reject them, and ask any open questions. When I answer, update the spec and remove the resolved markers.

Then tell me the next step: review the spec, set `Status: Approved`, then run `/spec-plan`.

## Revise a spec

1. Use the spec that matches the current `spec/NNN-name` branch. If there is none, ask me which spec to revise. Uncommitted changes are allowed: leave the ones outside the spec folder alone.
2. If the spec is `Implemented`, stop and tell me that it needs a new spec.
3. Read the spec and the current template. Change only what I asked for and what the template or writing rules now require. Keep my own edits and earlier answers.
4. Keep existing R, AC and A numbers. Give new items the next free number, and do not reuse the numbers of removed items.
5. If the content of an `Approved` spec changes, set it back to `Draft`. If `plan.md` or `tasks.md` exists, tell me what is now out of date, but do not edit it.
6. Follow steps 5 and 6 of **Create a spec**, and list what changed.

## Writing rules

### Scope

- Every requirement must name its source: `prompt`, `answer`, a constraint (`C1`) or an assumption (`A1`). For example: `R3 (prompt, C1): The system MUST ...`
- If removing a requirement would still satisfy the request, it is not a requirement. Move it to Extension features.
- Do not add options, fallbacks, hints or settings that I did not ask for.
- List under Out of scope only what I ruled out.
- List at most three extension features. They are suggestions, not part of the spec.

### Questions, assumptions and constraints

- If a choice changes what the user sees or does, ask me. Mark it `[NEEDS CLARIFICATION]` under Open questions until I answer. Do not guess.
- Otherwise, record it as a numbered assumption (`A1`).
- Record my technical instructions as numbered constraints (`C1`), in my words. Also record existing behaviour that limits the feature, described without code names.

### Content

- Describe WHAT and WHY only. Package names, types and implementation details may appear only in the prompt and in constraints that I set.
- Number every requirement (`R1`) and acceptance criterion (`AC1`).
- Every requirement needs at least one acceptance criterion, and every criterion must reference the requirement it verifies.
- Every criterion must be objectively testable, with one action and one outcome to check.
- Do not write criteria for behaviour that no requirement covers.

## Limits

- Do not write a plan, tasks or code. Do not commit.
- When finished, return to the folder you started in. Stay on the spec branch.
