# Tasks: Container timeline

Spec: ./spec.md · Plan: ./plan.md

- Paths are under `internal/pkg/` unless they start with `test/`, `.claude/` or `CLAUDE.md`. `bubbletea/` is short for `host/app/bubbletea/`.
- The code, including tests, compiles after every task. Where a test needs something that does not exist yet, an earlier task adds it without behaviour.
- A "failing test" task is done when the new tests compile and fail for the expected reason, and all others pass. The task that follows makes them pass.
- When a task changes a constructor, it also updates existing callers and tests so that they compile and pass.

## Timeline storage

- [x] T1 (AC7, AC32): Add `TimelineEntry`, `TimelineEntryKind` with its constants, and the `TimelineRepository` interface to `host/domain`. Add `JSONLinesRepository[T]` to `host/infra/repository`, with `Append` and `Load` returning a "not implemented" error.
- [x] T2 (AC9, AC32): Write failing tests in `host/infra/repository/json_lines_repository_test.go`: entries load in the order they were appended; each is on disk when `Append` returns; the parent directory is created; a missing file loads as no entries; a last line that is cut short is skipped, as is an undecodable line elsewhere; a line longer than 64 KiB loads.
- [x] T3 (AC9, AC32): Implement `JSONLinesRepository`.
- [x] T4 (AC30): Write a failing test in `host/infra/repository/append_file_store_test.go` that `Append` creates a missing parent directory.
- [x] T5 (AC30): Make `AppendFileStore.Append` create the parent directory.

## Events

- [x] T6 (AC3, AC4, AC8, AC21): In `host/app/wms/wf`, add `OccurredAt` to `BaseWorkflowEvent`, `HasSteps` to `SkippedEvent`, and `TimedOutEvent`. Nothing sets or publishes them yet.
- [x] T7 (AC8): Give `WorkflowRunner` a clock and build `BaseWorkflowEvent` in one helper, without setting `OccurredAt`.
- [x] T8 (AC3, AC6, AC7, AC8, AC21): Write failing tests in `host/app/wms/workflow_runner_test.go`: every event has the clock's time at the moment it was published; a skipped event says whether the service defines steps for the workflow; a receive error during a step publishes an error event after the step's start event.
- [x] T9 (AC3, AC6, AC7, AC8, AC21): Set `OccurredAt` and `HasSteps` in `WorkflowRunner`.
- [x] T10 (AC4, AC5): Give `WorkflowGuard` and `WorkflowGuardFactory` the event manager and a clock, and update `ProjectControlFactory`. The guard does not publish yet.
- [x] T11 (AC4, AC5): Write failing tests in `host/app/wms/workflow_guard_test.go`: an expired timer publishes one `TimedOutEvent` with the workflow, the full and short container names and the time, including for a container that never reported; nothing is published for a workflow that completes in time; the error returned by `Wait` is unchanged.
- [x] T12 (AC4, AC5): Publish `TimedOutEvent` from `WorkflowGuard`.

## Recording

- [x] T13 (AC10): Add a mock timeline repository to `test/mocks/host/infra/repository`.
- [x] T14 (AC1): Give `StateDirectoryAuditor` a `TimelineRepository` and a clock, and update `ProjectControlFactory`. It does not use them yet. It keeps writing the step map and step meta files until T43.
- [x] T15 (AC1, AC2, AC3, AC4, AC6, AC7, AC8, AC9): Write failing tests in `host/app/audit/state_directory_auditor_test.go`, using real files: `run_started` and `run_completed` surround a successful and a failed callback, the latter with its error; each event in the plan's table of kinds produces its entry with all its fields; an entry has the event's time, even when delivered 2 seconds later; the start of a step, and everything before it, can be read while the callback is still running.
- [x] T16 (AC1, AC2, AC3, AC4, AC6, AC7, AC8, AC9): Record the timeline in `StateDirectoryAuditor`.
- [x] T17 (AC10, AC38): Write tests in `host/app/audit/state_directory_auditor_test.go`: when appending fails, the callback's result is returned unchanged and the failure is logged; events published outside `RecordExecutionEvent` write no files. The second fails until T18.
- [x] T18 (AC10, AC38): Make `StateDirectoryAuditor` ignore events outside `RecordExecutionEvent`.
- [x] T19 (AC1, AC2): Write failing tests in `host/app/project_control_test.go`: `Start`, `Stop`, `Restart`, `Rebuild` and `Destroy` are each recorded, and each waits for events to be delivered before its callback returns, when it succeeds and when it fails.
- [x] T20 (AC1, AC2): Drain events in `ProjectControl` at the end of every recorded callback.
- [x] T21 (AC2): Write a failing test in `host/infra/grpc/asynchronous_server_test.go` that `Stop` returns only after a running handler has returned.
- [x] T22 (AC2): Create the gRPC server with `grpc.WaitForHandlers(true)`.

## Interpretation

- [x] T23 (AC12): Add `Timeline`, `ContainerTimeline`, `WorkflowTimeline`, `StepTimeline` and their statuses to `host/domain`, with `NewTimeline` returning an empty timeline.
- [x] T24 (AC12, AC13, AC14, AC19, AC20, AC21, AC22, AC23): Write failing tests in `host/domain/timeline_test.go` for structure: one container per replica; a container without shown workflows is left out; a recreated container is listed once with both workflows; workflows and steps keep the order in which they happened; offsets and durations; the rule for which workflows are shown, including skipped with and without steps, and timed out without steps.
- [x] T25 (AC12, AC13, AC14, AC19, AC20, AC21, AC22, AC23): Implement the structure, offsets and visibility in `NewTimeline`.
- [x] T26 (AC15, AC16, AC17, AC24, AC25, AC26, AC30, AC32): Write failing tests in `host/domain/timeline_test.go` for status: each of the five workflow statuses; the three container statuses and their precedence; a failed pre-stop workflow in a successful run; a lost connection followed by a timeout stays failed; a completion after a timeout stays timed out, as does a late start or skip; a repeated workflow in a restarted container; an unfinished step; unknown kinds are ignored.
- [x] T27 (AC15, AC16, AC17, AC24, AC25, AC26, AC30, AC32): Implement statuses in `NewTimeline`.

## List of commands

- [x] T28 (AC11, AC16, AC38): Write failing tests in `bubbletea/models/execution_event_history/model_test.go`: interrupted, succeeded and failed commands show those statuses; a directory without `event.json` is not listed and causes no error.
- [x] T29 (AC11, AC16, AC38): Implement the "interrupted" status and skip missing records in `execution_event_history`.

## Container list

- [x] T30 (AC12): Add the `ContainerSelected`, `TimelineFocused` and `TimelineUnfocused` messages to `bubbletea/messages`, and a `container_list` model that renders nothing. The existing messages stay until T42.
- [x] T31 (AC12, AC15, AC33, AC36): Write failing tests in `bubbletea/models/container_list/model_test.go`: replicas are listed separately and no workflows are listed; statuses can be told apart in plain text; up/down and `k`/`j` select, enter focuses the timeline and esc returns to the list of commands; the selection is visible in a short pane, when names wrap and after a resize; a result for a command that is no longer highlighted is discarded; entering before loading has finished still selects the first container.
- [x] T32 (AC12, AC15, AC33, AC36): Implement `container_list`.

## Container timeline

- [x] T33 (AC29): Add a `container_timeline` model that renders nothing, with its key map and styles.
- [x] T34 (AC20, AC24, AC29, AC30, AC31): Write failing tests in `bubbletea/models/container_timeline/model_test.go` for content: headings with status, number of steps and offset, for every status, in plain text; offsets below and above one minute; steps with and without a name, with command, working directory, exit code, duration and all 1,000 lines of output; a step without output; an unfinished step with partial output and no exit code or duration.
- [x] T35 (AC20, AC24, AC29, AC30, AC31): Implement loading and rendering in `container_timeline`, with every workflow expanded.
- [x] T36 (AC27, AC28, AC34): Write failing tests in `bubbletea/models/container_timeline/model_test.go` for expansion: which statuses start expanded; the first workflow is selected at the start; up/down and `k`/`j` select; enter expands or collapses only the selected workflow.
- [x] T37 (AC27, AC28, AC34): Implement selection and expansion.
- [x] T38 (AC33, AC35, AC36): Write failing tests in `bubbletea/models/container_timeline/model_test.go` for scrolling: each page, half-page, home and end key scrolls without changing the selection; the first and last line of each expanded workflow can be reached; the selected heading is visible after a selection change and after a resize, with lines that wrap; esc returns to the container list.
- [x] T39 (AC33, AC35, AC36): Implement scrolling, line wrapping and esc.

## Switch over

- [x] T40 (AC18, AC33): Write failing tests: in `bubbletea/models/execution_event_overview/model_test.go`, a run without workflows shows the message that no workflows ran; in `bubbletea/views/workflow_log/view_test.go`, the key sequence in AC33 moves focus and selection as described.
- [x] T41 (AC18, AC33): Use `container_list` and `container_timeline` in `execution_event_overview` and `workflow_log`, and show the message when there are no containers to list.
- [x] T42 (AC12): Delete `workflow_event_tree`, `workflow_event_output`, their tests, and the messages only they used.
- [x] T43 (AC37): Stop writing the step map and step meta files. Delete `ContainerStepMap`, `WorkflowStepLogMeta` and their repository interfaces, and update `StateDirectoryAuditor`, `ProjectControlFactory` and their tests.

## Finish

- [x] T44: Update the Events section of `CLAUDE.md`, and the note about display order in `.claude/rules/workflows.md`.
- [x] T45: `make lint` and `make test` pass, and `go test -race` passes for `host/app/...` and `host/infra/...`.
- [x] T46 (AC9, AC37, AC38): Check manually against the example project, using Docker: `kill -9` during a sleeping step leaves the timeline up to that step, and `wflogs` lists the command as interrupted; `start`, `stop`, `restart`, `rebuild` and `destroy`, each with a passing and a failing step, have the same exit code, error message and order of workflows as on `main`; `solo clean --yes` leaves no state directory.
- [x] T47: `make lint` and `make test` pass after any fixes from T46.
