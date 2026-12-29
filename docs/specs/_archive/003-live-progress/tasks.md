# Tasks: Live progress for lifecycle commands

Spec: ./spec.md · Plan: ./plan.md

## Tasks

In the order they must be done. Each task references the acceptance criteria it helps to satisfy or, if there are none, the requirement or constraint that needs it. A task that writes a failing test names the task that makes it pass.

Paths are below `internal/pkg/host`, except those that start with `cmd` or `.claude`. `models` and `views` are in `app/bubbletea`.

### Shared conversion

- [x] T1 (AC4, AC23): Move the conversion of an event to a timeline entry from the auditor to `wf.NewTimelineEntry`
    - Files: `app/wms/wf/timeline_entry.go` (new), `app/audit/state_directory_auditor.go`
    - Done when: the auditor uses `wf.NewTimelineEntry`, and `app/audit/state_directory_auditor_test.go` passes unmodified

### Root entry, in both displays

- [x] T2 (AC26, AC28, AC36): Write failing tests for the root entry without live updates (fails until T4)
    - Files: `models/container_list/model_test.go`, `views/workflow_log/view_test.go`, `app/bubbletea/messages/container_selected.go` (new message `ContainerDeselected`)
    - Covers: the root entry is first and has no status symbol; entering a command selects it and shows no timeline; moving to it from a container keeps the focus in the container list
    - Existing tests: update only those that check the selection on entering a command, or the lines of the list
    - Done when: the tests compile, and fail because the first container is still selected and no root entry is listed
- [x] T3 (AC13, AC36): Clear `container_timeline` when it receives `ContainerDeselected`
    - Files: `models/container_timeline/model.go`
    - Done when: the pane then shows "Select a container to view its timeline", and its existing tests pass unmodified
- [x] T4 (AC26, AC28, AC36): Add the root entry, `Containers`, to `container_list`
    - Files: `models/container_list/model.go`
    - Done when: the tests from T2 pass, and the existing tests of `execution_event_overview` pass unmodified

### Live container list

- [x] T5 (AC5, AC8, AC11, AC15, AC28): Write failing tests for `container_list` with live updates (fails until T6)
    - Files: `models/container_list/model_test.go`, `models/container_list/model.go` (`WithLiveUpdates()` that does nothing), `app/bubbletea/messages/progress.go` (new message `TimelineEntryReceived`)
    - Covers: each key in `DefaultKeyMap()` after an update; escape changes nothing; the root entry stays selected when containers appear, and is first without a symbol; the selected container is kept when one that sorts before it appears
    - Done when: the tests compile, and fail because no containers are listed
- [x] T6 (AC5, AC8, AC11, AC15, AC28): Implement `WithLiveUpdates()` in `container_list`
    - Files: `models/container_list/model.go`
    - Done when: the tests from T5 pass, and those from T2 still pass

### Live container timeline

- [x] T7 (AC5, AC15, AC29, AC30): Write failing tests for the workflows of `container_timeline` with live updates (fails until T8)
    - Files: `models/container_timeline/model_test.go`, `models/container_timeline/model.go` (`WithLiveUpdates()` that does nothing)
    - Covers: each key in `DefaultKeyMap()` and the page keys after an update; the selected workflow and the focus are kept; a collapsed workflow stays collapsed when it gets a new step; an expanded workflow stays expanded when it succeeds
    - Done when: the tests compile, and fail because received entries are not shown
- [x] T8 (AC5, AC9, AC10, AC15, AC29, AC30): Build the selected container's workflows from the entries received
    - Files: `models/container_timeline/model.go`
    - Done when: the tests from T7 pass, and the existing tests pass unmodified
- [x] T9 (AC14): Write failing tests for step output with live updates (fails until T10)
    - Files: `models/container_timeline/model_test.go`, `app/bubbletea/messages/progress.go` (new message `StepOutputReceived`)
    - Covers: output of an unfinished step is shown when received; output received before its container was selected is shown on selection
    - Done when: the tests compile, and fail because the output is not shown
- [x] T10 (AC14): Show step output from the output received, sharing the conversion of line endings with output from files
    - Files: `models/container_timeline/model.go`
    - Done when: the tests from T9 pass, and the existing tests pass unmodified
- [x] T11 (AC16, AC17): State that no workflows ran only when `ExecutionEventEnded` is received and there are no containers
    - Files: `models/container_timeline/model.go`, `app/bubbletea/messages/progress.go` (new message `ExecutionEventEnded`, which carries the command's error)
    - Done when: the code compiles and existing tests pass unmodified. The tests for this are in T15

### Progress view

- [x] T12 (R6, C1): Add `WithLiveUpdates()` to `execution_event_overview`, passing it to both sub models
    - Files: `models/execution_event_overview/model.go`
    - Done when: the option compiles, and the existing tests of `execution_event_overview` and `workflow_log` pass
- [x] T13 (AC14): Write a failing test for `EventForwarder` (fails until T14)
    - Files: `views/workflow_progress/event_forwarder_test.go` (new), `views/workflow_progress/event_forwarder.go` (new, sends nothing)
    - Covers: output is sent as it is published
    - Done when: the test compiles, and fails because no message is sent
- [x] T14 (AC9, AC10, AC14): Implement `EventForwarder`, using `wf.NewTimelineEntry` for timeline entries
    - Files: `views/workflow_progress/event_forwarder.go`
    - Done when: the test from T13 passes. Output is combined in the auditor's order, standard error first
- [x] T15 (AC4, AC6, AC7, AC9, AC10, AC12, AC13, AC16, AC17, AC27): Write failing tests for what the view shows (fails until T16)
    - Files: `views/workflow_progress/view_test.go` (new), `views/workflow_progress/view.go` (new, an empty `View` that takes the command and a clock)
    - Covers: the panes match those of `execution_event_overview` reading the auditor's recording of the same events at the same size; a second `tea.WindowSizeMsg`; workflows from both phases; an unfinished step, then its exit code and duration in the next draw; moving from the root entry to the first container and back; no workflows before and after the command ends; other recordings are not listed
    - Done when: the tests compile, and fail because the view is empty
- [x] T16 (AC4, AC6, AC7, AC9, AC10, AC12, AC13, AC16, AC17, AC27): Show the heading, `Workflow Progress`, above `execution_event_overview` with live updates
    - Files: `views/workflow_progress/view.go`
    - Done when: the tests from T15 pass
- [x] T17 (AC1, AC7, AC18, AC19, AC20, AC22, AC33): Write failing tests for running the command and for Ctrl+C (fails until T18)
    - Files: `views/workflow_progress/view_test.go`
    - Covers: `Init` runs the command; the start is sent once, with the time from the clock, before the command runs; the view still responds to keys after the command ends, with and without an error; Ctrl+C returns `tea.Interrupt` before the end and `tea.Quit` after it; the command's error is kept unchanged, and none is kept after a success
    - Done when: the tests compile, and fail because `Init` does not run the command
- [x] T18 (AC1, AC7, AC18, AC19, AC20, AC22, AC33): Run the command from `Init`, keep its error and handle Ctrl+C
    - Files: `views/workflow_progress/view.go`
    - Done when: the tests from T17 pass

### Interrupting

- [x] T19 (AC35): Write a failing test for `InterruptProcessGroup` (fails until T20)
    - Files: `infra/terminal/terminal_test.go` (new), `infra/terminal/terminal.go` (new, does nothing)
    - Covers: the test binary runs itself in its own process group with a sleeping child, and the child has exited when the function returns
    - Done when: the test compiles, fails because the child is still running, and leaves no process behind
- [x] T20 (AC20, AC35): Implement `InterruptProcessGroup`: send SIGINT to the process group, then wait for child processes to exit
    - Files: `infra/terminal/terminal.go`
    - Done when: the test from T19 passes

### Connecting the commands

- [x] T21 (AC19, AC20, AC21, AC22, AC33, AC35): Add `showProgress`, which starts the display, returns the command's error, and calls `InterruptProcessGroup` only for `tea.ErrInterrupted`
    - Files: `cmd/solo/subcommand/progress.go` (new)
    - Done when: `go build ./cmd/solo` succeeds. The plan has no unit tests for this function; M1, M4 and M5 check it
- [x] T22 (AC1, AC3, AC18): Pass the `ProjectControl` method to `showProgress` in the five lifecycle commands
    - Files: `cmd/solo/subcommand/start.go`, `stop.go`, `restart.go`, `destroy.go`, `rebuild.go`
    - Done when: `go build ./cmd/solo` succeeds, only the `RunE` functions have changed, and `clean.go`, `wflog.go` and `root.go` have not

### Finish

- [x] T23: Update the documentation listed in the plan
    - Files: `.claude/rules/cli-commands.md`
    - Done when: the rule that commands "call one method" also describes passing that method to the progress display
- [x] T24: Run `make lint` and `make test`
    - Done when: both pass

## Manual checks

The plan has the steps and expected results. The owner runs these after the last task, and only the owner can confirm them.

- [ ] M1 (AC1, AC7): The display opens for all five commands, and `restart` and `rebuild` show both phases in one timeline
- [ ] M2 (AC2, AC3, AC25): The display opens only after a confirmation is accepted, and never for `clean`
- [ ] M3 (AC14): Output from a real container appears line by line while its step runs
- [ ] M4 (AC20, AC35): Ctrl+C while running closes the display, exits non-zero and leaves no Docker Compose process
- [ ] M5 (AC19, AC21, AC22, AC33, AC34): The terminal, exit code and error are right after closing, and the project is locked until then
- [ ] M6 (AC23): Recordings made before and after this feature match
