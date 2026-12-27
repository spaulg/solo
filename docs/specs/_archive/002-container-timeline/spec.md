# Container timeline

Status: Implemented <!-- Draft | Approved | Implemented -->

## Problem

Developers use `solo wflogs` to find out what happened during an earlier lifecycle command. It cannot tell them the whole story:

- It lists workflows, with the containers that ran them beneath. To follow one container, a developer must visit every workflow and piece the order together.
- A step that hung or was interrupted is missing, although it is usually the one the developer is looking for. So are workflows that timed out before finishing a step.
- Skipped workflows are missing, so a replica that skipped a once-per-service workflow looks as if something went wrong.
- Nothing shows when a step ran or how long it took, and step names from `solo.yml` are not shown.

Most of this is not recorded, so it cannot be recovered after the command ends.

## Current behaviour

- `start`, `stop`, `restart`, `rebuild` and `destroy` are recorded and listed by `solo wflogs`. `clean` is not listed, and deletes all earlier records when it succeeds.
- `solo wflogs` has a list of recorded commands above two panes: a tree of workflows and their containers, and the output of the selected container's steps for that workflow.
- Only a step's output, and its command, working directory and exit code once it finishes, are recorded.
- Every container reports every workflow name for the command, including workflows for which its service defines no steps. These can be reported as completed or as skipped.
- When a step exits non-zero, the remaining steps of that workflow do not run in that container.
- A failed pre-stop or pre-destroy workflow does not fail the command. A failed start workflow does.
- The list of commands shows an interrupted command as "succeeded", although whether each command ended is recorded.
- `solo wflogs` cannot be opened while a lifecycle command is running on the same project.
- Keys in `solo wflogs`:
  - list of commands: up/down (or `k`/`j`) and page up/page down (or `b`/`f`, space) change the selection; enter moves to the tree;
  - tree: up/down (or `k`/`j`) change the selection; enter moves to the output pane; esc returns to the list of commands;
  - output pane: up/down (or `k`/`j`) scroll by a line, page up/page down (or `b`/`f`, space) by a page, `u`/`d` (or ctrl+u/ctrl+d) by half a page; home (or `g`) goes to the top and end (or `G`) to the bottom; esc returns to the tree;
  - ctrl+c closes it from anywhere.

## Requirements

A **recorded command** is a run of `start`, `stop`, `restart`, `rebuild` or `destroy`. Its **timeline** is the ordered record of what happened during it.

### Recording

- R1: Every recorded command MUST have a timeline containing the start of the command and, unless it was interrupted, its end and result.
- R2: The timeline MUST contain, for each container and workflow, that the workflow started, completed (and whether it succeeded), was skipped, timed out, or lost its connection to the container.
- R3: The timeline MUST contain the start of each step, with its name, command and working directory, and its completion, with its exit code.
- R4: Each entry MUST carry the time at which the event happened in Solo, not the time at which it was recorded.
- R5: An entry MUST be recorded as the event happens, so that everything up to an interruption is available afterwards.
- R6: A failure to record a timeline entry MUST NOT change the result of the command, and MUST be logged.

### List of commands

- R7: `solo wflogs` MUST list a command that did not end as "interrupted".

### Container list

- R8: When a recorded command is selected, `solo wflogs` MUST list each container that has a workflow shown under R14, in place of the tree of workflows. Each replica MUST be listed separately.
- R9: A container name that is used both before and after a container is recreated during one command MUST be listed once.
- R10: Each container MUST show one status, distinguishable without colour. The first that applies is used: **failed**, if any of its workflows failed, timed out or lost its connection; **incomplete**, if any of its workflows did not finish; otherwise **succeeded**.
- R11: When there are no containers to list, `solo wflogs` MUST say that no workflows ran for the command instead of showing empty panes.

### Timeline pane

- R12: When a container is selected, the other pane MUST show its workflows in the order in which they happened.
- R13: Each workflow and step in the timeline pane MUST show when it started, or for a workflow that never started, when it was skipped or timed out, as the time since the command started.
- R14: The timeline pane MUST show every workflow that ran a step, and every workflow that was skipped, timed out or lost its connection. A workflow for which the service defines no steps MUST NOT be shown, unless it timed out or lost its connection.
- R15: Each workflow MUST show its status, distinguishable without colour: succeeded, failed, skipped, timed out or incomplete. A lost connection counts as failed. A workflow that finishes after it has timed out MUST remain timed out.
- R16: Workflows MUST be expandable and collapsible, individually. Failed, timed out and incomplete workflows MUST start expanded, and all others collapsed.
- R17: An expanded workflow MUST show each step that started, in order, with its name (if it has one), command, working directory, exit code, duration and full recorded output.
- R18: A step that started but did not finish MUST be shown as not finished, with the output received up to that point and without an exit code or duration.
- R19: A collapsed workflow MUST show how many of its steps ran.

### Damaged records

- R20: When a timeline contains an entry of a kind that `solo wflogs` does not recognise, or its last entry is incomplete, `solo wflogs` MUST show the remaining entries.

### Navigation

- R21: In the container list, the keys MUST act as listed under Current behaviour for the tree.
- R22: In the timeline pane, up/down (or `k`/`j`) MUST select the previous or next workflow, and enter MUST expand or collapse the selected one. The first workflow MUST be selected when a container is selected.
- R23: In the timeline pane, the page, half-page, home and end keys listed under Current behaviour for the output pane MUST scroll without changing the selected workflow, so that every line can be reached.
- R24: Esc in the timeline pane MUST return to the container list.
- R25: When the selection changes or the terminal is resized, the selected container or workflow heading MUST be visible.

### Must not change

- R26: Exit codes, error messages, the workflows that run and their order MUST be unaffected.
- R27: `clean` MUST NOT be listed in `solo wflogs`, and a successful `clean` MUST leave no Solo state directory behind.

## Acceptance criteria

### Recording

- AC1 (R1): Given a project, when each of `start`, `stop`, `restart`, `rebuild` and `destroy` is run, then each has a timeline with its start, its end and its result.
- AC2 (R1): Given a workflow step that exits 1 during `start`, when the command ends, then the timeline records the command as failed with its error.
- AC3 (R2): Given a service with 3 replicas and steps for `first_pre_execute_service`, when `start` is run, then the timeline has that workflow as started and completed for one replica and as skipped for the other two.
- AC4 (R2): Given a workflow that exceeds its timeout, when the timeout expires, then the timeline records that it timed out for that container.
- AC5 (R2): Given a container that never contacts Solo, when the timeout of the first awaited workflow expires, then the timeline records that the workflow timed out for that container.
- AC6 (R2): Given a step in progress, when the connection to its container is lost, then the timeline records the lost connection for that workflow and container.
- AC7 (R3): Given a named step that exits 3, when it has run, then the timeline has its start with its name, command and working directory, and its completion with exit code 3.
- AC8 (R4): Given recording is delayed by 2 seconds, when an event happens, then the time on its entry is within 100 milliseconds of when it happened.
- AC9 (R5): Given a step that is still running, when Solo is killed, then the timeline contains the start of the step and every earlier entry.
- AC10 (R6): Given the timeline cannot be written, when `start` is run, then its result and exit code are the same as when it can be written, and the failure is in Solo's log.

### List of commands

- AC11 (R7): Given one command that was killed while running, one that succeeded and one that failed, when `solo wflogs` is opened, then they are listed as interrupted, succeeded and failed.

### Container list

- AC12 (R8): Given a service with 3 replicas and another with 1, both with workflow steps, when a `start` that created them is selected, then 4 containers are listed and no workflows are listed among them.
- AC13 (R8): Given a service without workflow steps, when a successful `start` that created its container is selected, then the container is not listed.
- AC14 (R9): Given a running project whose service has pre-destroy and pre-execute steps, when a `rebuild` is selected, then each container is listed once, and its timeline shows both workflows.
- AC15 (R10): Given one container whose workflows all succeeded, one with a failed workflow and one with an unfinished workflow, when the list is shown with colour removed, then they can be told apart as succeeded, failed and incomplete.
- AC16 (R10): Given a pre-stop step that exits 1, when the `stop` is selected, then the command is listed as succeeded and the container as failed.
- AC17 (R10): Given a container with both a timed out and an unfinished workflow, when the list is shown, then the container is failed.
- AC18 (R11): Given every service is already running, when `start` is run and then selected, then a message says that no workflows ran for it.

### Timeline pane

- AC19 (R12): Given a container with pre-execute and post-execute steps, when a `start` that created it is selected, then the pre-execute workflows are shown before the post-execute workflows.
- AC20 (R13): Given a step that started 12.3 seconds after its command, when its workflow is expanded, then the step shows `+12.3s`, and every workflow, including skipped and timed out ones, shows a time in the same form.
- AC21 (R14): Given a service with steps only for `pre_execute_container`, when its containers are selected, then no other workflow is shown, including those reported as skipped.
- AC22 (R14): Given the replicas in AC3, when a replica that skipped the workflow is selected, then the workflow is shown as skipped.
- AC23 (R14): Given the container in AC5, whose service defines no steps for the workflow, when it is selected, then the workflow is shown as timed out.
- AC24 (R15): Given a workflow in each status, when the timeline is shown with colour removed, then all five can be told apart.
- AC25 (R15): Given a workflow that lost its connection, when its container is selected, then it is shown as failed.
- AC26 (R15): Given a workflow that completes after its timeout while Solo is still waiting for another container, when its container is selected, then it is shown as timed out.
- AC27 (R16): Given a container with one workflow in each status, when it is selected, then the failed, timed out and incomplete ones are expanded and the others collapsed.
- AC28 (R16): Given two collapsed workflows, when one is expanded and then collapsed, then the other remains collapsed throughout.
- AC29 (R17): Given a workflow with a named step and an unnamed step that each produce 1,000 lines, when it is expanded, then both are shown in the order they ran, with command, working directory, exit code, duration and all 1,000 lines, and the first also with its name.
- AC30 (R18): Given the step in AC9 had printed a line, when its container is selected, then the step is shown as not finished, with that line and without an exit code or duration.
- AC31 (R19): Given a workflow that ran 3 steps, when it is collapsed, then its heading shows that 3 steps ran.

### Damaged records

- AC32 (R20): Given a timeline with one entry of an unknown kind and a last entry that is cut short, when it is selected, then all other entries are shown and no error is reported.

### Navigation

- AC33 (R21, R24): Given two containers, when enter, down, enter, esc and esc are pressed in turn from the list of commands, then focus moves to the container list, the second container is selected, focus moves to the timeline pane, back to the container list and back to the list of commands.
- AC34 (R22): Given a container with three workflows, when it is selected, then the first workflow is selected; when down, down and up are pressed in the timeline pane, then the second is selected; and when enter is pressed twice, then only that workflow expands or collapses, and then returns to how it was.
- AC35 (R23): Given a container with two expanded workflows, each longer than the pane, when each scrolling key is pressed, then the timeline scrolls as listed under Current behaviour, the first and last line of each workflow can be displayed, and the selected workflow is unchanged.
- AC36 (R25): Given more containers and more workflows than fit in their panes, when the last one is selected in each pane, and when the terminal is then made shorter, then the selected container and workflow heading are visible.

### Must not change

- AC37 (R26): Given the same project, when each recorded command is run before and after this feature, once succeeding and once failing, then the exit code, error message and order of workflows are the same.
- AC38 (R27): Given a project with recorded commands, when `solo clean --yes` succeeds, then the state directory does not exist. Given a `clean` that fails, when `solo wflogs` is opened, then the `clean` is not listed.

## Out of scope

- Recording or showing Docker Compose activity, such as building images and creating, starting, stopping and removing containers, networks and volumes. This will have its own spec.
- Workflows that run on the host.
- Recording when the container's own command starts. Solo is not told when this happens, and the timeline shows only what was recorded.
- Showing progress while a lifecycle command is running (spec 001).
- Commands recorded by older versions of Solo. None will exist.
- Limiting how many recorded commands are kept.

## Open questions

None.
