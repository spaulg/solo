# Workflow progress display

Status: Approved <!-- Draft | Approved | Implemented -->

## Problem

The `start`, `stop`, `restart`, `destroy`, `rebuild` and `clean` commands print nothing until they finish or fail. Workflows can run for minutes (installing packages, fetching dependencies), so a developer cannot tell whether Solo is working, which container is slow, or which step is stuck. The only way to find out is to read the logs or run `solo wflogs` afterwards.

Developers using Solo need to see, while the command runs, what each container is doing. The display should feel like a live version of `solo wflogs` for the current command, without the list of previous commands.

## Requirements

### Display

- R1: When both input and output are an interactive terminal, `start`, `stop`, `restart`, `destroy`, `rebuild` and `clean` MUST show a full-screen progress display that updates while the command runs.
- R2: The display MUST follow the `solo wflogs` layout without its list of previous commands: a heading, a tree of workflows with the containers under each, and a pane showing the output of the selected container's workflow. It MUST cover only the current command.
- R3: The tree MUST list each replica of a service separately. Workflows MUST appear in their definition order, as in `solo wflogs`. A workflow that is skipped, or has no steps, for a container MUST NOT be listed for that container, unless it failed or timed out.
- R4: Containers the command is waiting for that have not yet reported in MUST be shown as waiting.
- R5: Each container listed under a workflow MUST be shown as running, succeeded or failed. All states, including waiting, MUST be distinguishable without relying on colour.
- R6: The output pane MUST show, in the order they ran, each step's command, working directory and output, and its exit code once finished. Output from a running step MUST appear as it is received.
- R7: The display MUST reflect a change or new output within 1 second of Solo receiving it, without user input.
- R8: For commands that both stop or destroy and then start (`restart`, `rebuild`), the workflows from both parts MUST be shown in the same tree and remain available to view.

### Navigation

- R9: The keys for moving through the tree, entering and leaving the output pane, and scrolling MUST be the same as in `solo wflogs`. The exception is Esc in the tree, which MUST do nothing, because there is no list of previous commands to return to.
- R10: The first container under the first workflow in the tree MUST be pre-selected as soon as the tree has an entry, and MUST remain the selection until the user navigates. The display MUST NOT move the selection to follow whichever container is running. The latest output of the selected entry MUST be kept in view until the user scrolls. Once the user navigates or scrolls, updates MUST NOT change the selection or scroll position respectively.
- R11: Ctrl+C MUST end the command while it is still working, as it does today.

### Failures and completion

- R12: When a workflow fails, the display MUST identify the container, the workflow and the failed step with its exit code. Progress for the other containers MUST continue to be shown.
- R13: When a workflow times out, the display MUST show the affected container as failed because of a timeout.
- R14: When the command's work finishes, whether it succeeded or failed, the display MUST stay open, show the overall result and how to close it, and remain navigable until the user closes it with Ctrl+C, as in `solo wflogs`. The exception is a `clean` that reaches its cleanup (R23). The output of every workflow in the run MUST be viewable while the display is navigable, using the recorded output rather than keeping the whole run's output in memory.
- R23: `clean` deletes the recorded output, so when the display is shown and `--yes` was not given, it MUST pause after the containers have been destroyed and before anything is deleted. While paused, the display MUST remain navigable, state that cleanup is waiting for permission, and show the key that starts it, which MUST NOT be one of the navigation keys. Ctrl+C while paused MUST end the command without deleting anything. With `--yes`, cleanup MUST start without pausing.
- R24: Once cleanup starts, the display MUST change to show that cleanup is running, and output is no longer viewable. The command MUST exit as soon as cleanup finishes or fails, without waiting for a key. If destroying the containers fails, cleanup MUST NOT be offered or run, as today, and R14 applies.
- R15: Closing the display after the work has finished MUST NOT affect the exit code, which MUST reflect the outcome of the command. While the display is only waiting to be closed, it MUST NOT prevent other Solo commands from running on the project.
- R16: After the display closes, a summary of each container's final state MUST remain in the terminal, including the workflow, step and exit code (or timeout) of every failure. The terminal MUST be left in a usable state, whether the command succeeded, failed or was interrupted.
- R22: When a pre-stop or pre-destroy workflow fails or times out, its container MUST be shown as failed (R12, R13), but the command carries on, so the display and summary MUST present the failure as a warning. If nothing else fails, the overall result MUST be shown as succeeded with warnings.

### Compatibility

- R17: This feature MUST NOT change exit codes, error messages, the workflows that run, or the history recorded for `solo wflogs`. The command MUST be recorded as complete when its work finishes, not when the display is closed.
- R18: The display MUST remain usable when the terminal is resized. Tree entries that do not fit MUST be reachable by navigating.
- R19: The display MUST appear only after any confirmation prompt (`destroy`, `rebuild`, `clean`) has been accepted.
- R20: When there are no containers to wait for (for example, `start` when every service is already running), the command MUST complete and exit without showing an empty display.
- R21: When input or output is not an interactive terminal, the commands MUST NOT show the display or any other progress output, and MUST exit as soon as the work finishes. Confirmation prompts and error messages MUST be unchanged.

## Acceptance criteria

- AC1 (R1, R2): Given a service with workflow steps, when `solo start` is run in an interactive terminal, then a full-screen display shows a heading, a workflow and container tree and an output pane, and no previous commands.
- AC2 (R3): Given a service with 3 replicas and a `first_pre_start_container` workflow, when `solo start` is run, then 3 separate containers are listed under that workflow, each with its own state.
- AC3 (R3): Given a service with steps only for `first_pre_start_container`, when `solo start` completes successfully, then no other workflow was listed for its containers.
- AC4 (R4): Given a container that has not yet reported in, when the display is shown, then the container is shown as waiting.
- AC5 (R5): Given colour output is disabled, when containers are waiting, running, succeeded and failed, then each state can be told apart from its text or symbol.
- AC6 (R6, R7): Given a step that prints a line every 2 seconds, when its container is selected, then each line appears within 1 second of Solo receiving it, before the step finishes, with no key pressed.
- AC7 (R6): Given a workflow with two finished steps, when its container is selected, then both steps are shown in the order they ran, with command, working directory, output and exit code.
- AC8 (R8): Given a running project with workflows for both parts, when `solo restart` or `solo rebuild` is run, then the pre-stop or pre-destroy workflows can still be selected once the start workflows are listed.
- AC9 (R9): Given the display is active, when each navigation key supported by the `solo wflogs` tree and output pane is pressed, then it has the same effect as in `solo wflogs`, except Esc in the tree, which does nothing.
- AC10 (R10): Given the user has not pressed a key, when the first entries appear in the tree, then the first container under the first workflow is selected and its latest output is in view; when other containers or later workflows start running, then the selection does not change.
- AC11 (R10): Given the user has selected a container and scrolled up in its output, when new output arrives for any container, then the selection and scroll position do not change.
- AC12 (R11, R16): Given the command is still working, when Ctrl+C is pressed, then the command ends with a non-zero exit status, the cursor is visible, and typed input is echoed.
- AC13 (R12): Given two containers, one with a step that exits with code 2 and one with a longer successful step, when `solo start` is run, then the first is shown as failed with its workflow, step and exit code 2, and the second continues to update until it finishes.
- AC14 (R13): Given a workflow that is still running when Solo stops waiting for it, when `solo start` is run, then its container is shown as failed because of a timeout.
- AC15 (R14): Given a command other than `solo clean` that succeeds, and another that fails, when the work finishes, then each display stays open with the overall result and how to close it, and another container's output can still be selected and scrolled.
- AC16 (R14, R23): Given running containers with a `pre_destroy_container` workflow that reported output, when `solo clean` is run without `--yes` and has destroyed the containers, then the display says cleanup is waiting for permission, that output can still be selected and scrolled, and the project's state directory has not been deleted.
- AC17 (R15): Given the work has finished and the display is open, when Ctrl+C is pressed, then the exit code is 0 if the command succeeded and 1 if it failed.
- AC18 (R15): Given the work has finished and the display is open, when another Solo command is run on the project from a second terminal, then it is not blocked by the first.
- AC19 (R16): Given a command that succeeds, and another that fails, when each display is closed, then the terminal shows the final state of every container and the details of every failure, the cursor is visible, and typed input is echoed.
- AC20 (R17): Given the same project and outcome, when each command is run before and after this change, then the exit code, the error message and the steps listed by `solo wflogs` are the same.
- AC21 (R17): Given `solo start` has finished and the display is still open, when its history record is read, then it is already marked complete with the command's result, and closing the display does not change it.
- AC22 (R18): Given more tree entries than there are terminal rows, when the terminal is resized, then the display redraws to fit without corrupted lines, and every entry can be reached by navigating.
- AC23 (R19): Given `solo destroy`, `solo rebuild` or `solo clean` without `--yes`, when the prompt is waiting for an answer, then no progress display is shown; when it is declined, then none is shown at all.
- AC24 (R20): Given every service is already running, when `solo start` is run, then it exits with code 0 without showing the display or waiting for a key.
- AC25 (R21): Given output is redirected to a file, when any of the six commands succeeds with confirmation skipped where applicable, then the file is empty and the command exits without waiting for a key.
- AC26 (R21): Given input is not a terminal, when any of the six commands is run with confirmation skipped where applicable, then no display is shown and the command exits when the work finishes.
- AC27 (R22): Given a `pre_stop_container` step that exits with code 1, when `solo stop` or `solo restart` is run, then the display and summary show the container, workflow, step and exit code as a warning, the overall result is succeeded with warnings, and the exit code is 0.
- AC28 (R22): Given a `pre_destroy_container` step that exits with code 1, when `solo destroy`, `solo rebuild` or `solo clean` is run, then the display and summary show the container, workflow, step and exit code as a warning, the overall result is succeeded with warnings, and the exit code is 0.
- AC29 (R22): Given a `pre_stop_container` workflow that is still running when Solo stops waiting for it, when `solo stop` is run, then the display and summary show the timeout as a warning, and the exit code is 0.
- AC30 (R23, R24): Given `solo clean` is paused, when the user gives permission, then the display shows that cleanup is running, the state directory is deleted, and the command exits with code 0 without another key press, leaving the summary in the terminal.
- AC31 (R23): Given `solo clean` is paused, when Ctrl+C is pressed, then the command ends with a non-zero exit status, the containers have been destroyed, and the project's state directory, including the recorded output, has not been deleted.
- AC32 (R24): Given destroying the containers fails, when `solo clean` is run, then cleanup is not offered, nothing is deleted, and the display stays open until closed, with exit code 1.
- AC33 (R21, R23): Given input or output is not a terminal, when `solo clean --yes` is run, then it destroys the containers and cleans up without pausing.
- AC34 (R23, R24): Given running containers and an interactive terminal, when `solo clean --yes` is run, then the display is shown while the containers are destroyed, changes to show that cleanup is running without pausing, and the command exits with code 0 without any key being pressed.

## Out of scope

- New features for `solo wflogs`. Changes to the parts it shares with this display are allowed, provided it keeps working.
- Viewing previous commands from the progress display.
- Progress for container operations: building images, and creating, starting, stopping and removing containers. Image builds will be covered by a separate spec. Until then, containers are shown as waiting while images build.
- Controlling workflows from the display, such as retrying, skipping or cancelling a single container.
- Progress for tooling commands defined in `x-tools`.
- Changes to how workflows are defined, to their timeouts, or to whether a command waits for them or continues after a failure.

## Open questions

None.
