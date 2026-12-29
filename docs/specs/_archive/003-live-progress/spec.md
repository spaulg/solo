# Live progress for lifecycle commands

Status: Approved <!-- Draft | Approved | Implemented -->

## Prompt

Show live progress for start, stop, restart, destroy and rebuild solo commands, with the same display as wflogs, minus the command execution history. Reuse the existing bubbletea execution_event_overview model and sub models. Ignore clean. Ignore non-interactice command execution. Only implement workflow status currently supported by wflogs.

## Problem

`solo start`, `stop`, `restart`, `destroy` and `rebuild` print nothing while they run. A developer waiting on a
slow command cannot tell which container is busy, which workflow step it has reached, or whether something has
already failed. `solo wflogs` has that detail, but cannot be opened until the command has ended, because the project
is locked while the command runs.

Developers running these commands in a terminal should see the container and workflow detail that `wflogs` shows,
updated as it happens.

## Terms

- **Lifecycle command**: `start`, `stop`, `restart`, `destroy` or `rebuild`. `clean` is not included.
- **Progress display**: the full-screen display this feature adds to lifecycle commands.
- **Command execution history**: the list of previously recorded commands at the top of `wflogs`.
- **Container list**: the pane of `wflogs` that lists the containers of a recorded command, with their statuses.
- **Container timeline**: the pane of `wflogs` that shows the workflows, steps and step output of one container.
- **Root entry**: an entry in the container list that is not a container. It exists only so that something is selected
  before the user chooses a container.

## Constraints

- C1 (owner): "Reuse the existing bubbletea execution_event_overview model and sub models."
- C2 (owner): "Only implement workflow status currently supported by wflogs."
- C3 (existing behaviour): `wflogs` shows a workflow that has started but not ended as `incomplete`.
- C4 (existing behaviour): `destroy` and `rebuild` ask for confirmation before they start, unless `--yes` is given.
- C5 (existing behaviour): A project is locked from when a lifecycle command starts until Solo exits.
- C6 (existing behaviour): When a command fails, its error is printed to standard error and Solo exits with a non-zero
  code.
- C7 (existing behaviour): Ctrl+C interrupts a lifecycle command and any Docker Compose operation it has in progress.
  Containers may be left partly started or stopped.

## Assumptions

None.

## Requirements

### Display

- R1 (prompt, C4): The system MUST show the progress display while a lifecycle command runs. If the command asks for
  confirmation, the display MUST open only after the user confirms.
- R2 (prompt, C1, C2, C3): The progress display MUST use the container list and container timeline of `wflogs`, with the
  same layout, content, statuses, navigation keys and rules for which containers and workflows are shown. The only
  differences are those stated in this spec.
- R3 (prompt): The progress display MUST NOT show the command execution history. The key that returns to the history in
  `wflogs` MUST have no effect.
- R5 (answer): The container list MUST start with the root entry, in both the progress display and `wflogs`. It MUST be
  selected when the progress display opens and when the user enters a command in `wflogs`, stay selected until the user
  moves off it, and be selectable again. It MUST NOT have a status or a timeline.

### Live updates

- R6 (prompt, answer): New containers, workflows, steps, step output and status changes MUST appear within 250 ms of
  Solo receiving them, without user input.
- R7 (prompt, answer): Updates MUST NOT change which container or workflow is selected, which pane has keyboard focus,
  or whether a workflow that is already shown is expanded or collapsed. A workflow that was expanded while it was
  running MUST stay expanded when it succeeds.
- R8 (prompt): The progress display MUST NOT state that no workflows ran until the command has ended.

### Completion and interruption

- R9 (answer, C5, C6): When the command ends, whether it succeeded or failed, the progress display MUST stay open and
  navigable until the user presses Ctrl+C. Solo MUST then exit with the command's own exit code. The project MUST stay
  locked until then.
- R10 (answer, C7): Ctrl+C while the command is running MUST close the progress display, interrupt the command, including
  any Docker Compose operation in progress, and exit with a non-zero code.
- R11 (prompt, C6): When the progress display closes, the terminal MUST be restored to its previous state, as it is when
  `wflogs` closes. If the command failed, its error MUST then be printed to standard error.

### Unchanged behaviour

- R13 (prompt, answer): The behaviour and output of `clean` and `wflogs` MUST be unchanged, including what is recorded
  for `wflogs`. The only exception is the root entry in `wflogs` (R5).

## Acceptance criteria

- AC1 (R1)
    - Given an interactive terminal,
    - When each of the five lifecycle commands is run,
    - Then the progress display opens.
- AC2 (R1)
    - Given `destroy` or `rebuild` is run without `--yes`,
    - When the user answers `n` to the confirmation,
    - Then the command ends without opening the progress display.
- AC3 (R1)
    - Given `destroy` or `rebuild` is run without `--yes`,
    - When the user answers `y` to the confirmation,
    - Then the progress display opens.
- AC4 (R2)
    - Given a command that has ended with succeeded, failed, skipped and timed out workflows,
    - When its progress display is compared with `wflogs` for the same command at the same pane size,
    - Then, apart from which workflows are expanded, the container list and timelines have the same entries, order,
      symbols and wording.
- AC5 (R2)
    - Given a running command with two containers,
    - When the user presses each key that `wflogs` supports in the container list and container timeline, except the key
      that returns to the history,
    - Then the key has the same effect as in `wflogs`.
- AC6 (R2)
    - Given the progress display is open,
    - When the terminal is resized,
    - Then both panes are redrawn to fit the new size.
- AC7 (R2)
    - Given a running project with pre-stop, pre-destroy and pre-execute steps,
    - When `solo restart` or `solo rebuild` is run,
    - Then the workflows run before and after the containers are stopped or destroyed appear in one timeline per
      container, with times measured from the start of the command.
- AC8 (R3)
    - Given the container list of the progress display has keyboard focus,
    - When the user presses escape,
    - Then the selection and focus do not change.
- AC9 (R2, R6)
    - Given a step that runs for 10 seconds,
    - When the step is running,
    - Then its workflow is shown as `incomplete` and the step as `not finished`.
- AC10 (R6)
    - Given a step that is shown as `not finished`,
    - When Solo receives its completion,
    - Then its exit code and duration are shown within 250 ms.
- AC11 (R5)
    - Given the progress display has just opened and no key has been pressed,
    - When containers appear,
    - Then the root entry is still selected.
- AC12 (R5)
    - Given the root entry is selected and a container is listed,
    - When the user moves down,
    - Then the first container is selected and its timeline is shown.
- AC13 (R5)
    - Given the first container is selected,
    - When the user moves up,
    - Then the root entry is selected and no container's timeline is shown.
- AC14 (R6)
    - Given a step that prints a line every 2 seconds and whose workflow is expanded,
    - When Solo receives each line,
    - Then the line appears within 250 ms and before the step ends.
- AC15 (R7)
    - Given the user has selected the second container and one of its workflows,
    - When a container that sorts before it appears,
    - Then the same container and workflow are selected and the same pane has focus.
- AC16 (R8)
    - Given a command that has not yet recorded a workflow to show,
    - When the progress display is open,
    - Then it does not state that no workflows ran.
- AC17 (R8)
    - Given a command with no workflows to show,
    - When the command ends,
    - Then the progress display shows that no workflows ran.
- AC18 (R9)
    - Given a command that succeeds and another that fails,
    - When each command ends,
    - Then its progress display stays open and still responds to the navigation keys.
- AC19 (R9)
    - Given a command has succeeded and the progress display is open,
    - When the user presses Ctrl+C,
    - Then the display closes and Solo exits with 0.
- AC20 (R10)
    - Given a command that is starting containers or waiting for a workflow,
    - When the user presses Ctrl+C,
    - Then the display closes and Solo exits with a non-zero code.
- AC21 (R11)
    - Given the progress display is open,
    - When it closes after success, failure or interruption,
    - Then the terminal is restored: the earlier content is visible, the cursor is shown and typed input is echoed.
- AC22 (R11)
    - Given a workflow step that exits non-zero during `solo start`,
    - When the progress display has closed,
    - Then standard error has the same error message as before this feature.
- AC23 (R13)
    - Given the same project state,
    - When a command is run to completion before and after this feature,
    - Then both recordings contain the same workflows, steps, exit codes and statuses.
- AC25 (R13)
    - Given an interactive terminal,
    - When `solo clean` is run,
    - Then the progress display does not open.
- AC26 (R13)
    - Given existing recorded commands,
    - When `solo wflogs` is run,
    - Then, apart from the root entry, its history, container list, timeline and navigation are the same as before this
      feature.
- AC27 (R3)
    - Given a project with previously recorded commands,
    - When `solo start` is run,
    - Then the progress display lists no recorded commands.
- AC28 (R5)
    - Given containers are listed,
    - When the container list is shown, in the progress display or `wflogs`,
    - Then the root entry is first and has no status symbol.
- AC29 (R7)
    - Given the user has collapsed a running workflow,
    - When the workflow records a new step,
    - Then the workflow is still collapsed.
- AC30 (R7)
    - Given a running workflow is expanded,
    - When the workflow succeeds,
    - Then the workflow is still expanded.
- AC33 (R9)
    - Given a command has failed and the progress display is open,
    - When the user presses Ctrl+C,
    - Then the display closes and Solo exits with the same non-zero code as before this feature.
- AC34 (R9)
    - Given a command has ended and its progress display is open,
    - When another `solo` command that needs the project lock is run from a second terminal,
    - Then that command fails because the project is locked.
- AC35 (R10)
    - Given a Docker Compose operation is in progress,
    - When the user presses Ctrl+C and Solo exits,
    - Then no Docker Compose process that Solo started is still running.
- AC36 (R5)
    - Given a recorded command with containers is highlighted in `wflogs`,
    - When the user enters it,
    - Then the root entry is selected and no container's timeline is shown.

## Out of scope

- The command execution history.
- Live progress for `clean`.
- Non-interactive command execution.
- Workflow statuses that `wflogs` does not currently support.

## Extension features

| Feature prompt | Description |
|----------------|-------------|
| Show whether the command is still running, succeeded or failed, with its error, in the live progress display of the lifecycle commands. | Adds the state and overall result of the command, which the display does not show. Valuable because the user would know whether Ctrl+C will interrupt the command or only close the display, and could see why a command failed next to the steps that caused it. |
| Show Docker Compose progress in the live progress display of the lifecycle commands, including image pulls, image builds and container creation. | Adds the work Docker Compose does before and between workflows, which `wflogs` does not show. Valuable because a first start can spend most of its time pulling or building images. |
| Add an option to close the live progress display automatically when a lifecycle command ends. | Returns to the shell without waiting for Ctrl+C. Valuable for chained commands, such as `solo start && ...`, and because it unlocks the project straight away. |

## Open questions

None.
