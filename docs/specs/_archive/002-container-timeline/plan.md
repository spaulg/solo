# Plan: Container timeline

Spec: ./spec.md

## Approach

Most of the data already flows through the event manager; the auditor discards it. The plan is to record it, then rebuild the lower half of `solo wflogs` on that record.

1. **Complete the events.** Stamp each workflow event with the time it happened. Add a timed out event, published by the workflow guard, and say on a skipped event whether the service defines steps for that workflow.
2. **Record a timeline.** The auditor appends one JSON object per line to `events.jsonl` in the run's audit directory. Step output keeps its own files. The step map and step meta files are no longer written.
3. **Make the end of a run reliable.** Handlers finish and events are drained before the end of the run is recorded.
4. **Interpret in one place.** A pure function in `host/domain` turns entries into containers, workflows and steps, with their statuses. It holds every rule about what is shown, so those rules are tested without a terminal.
5. **Replace the two panes.** `container_list` replaces `workflow_event_tree`, and `container_timeline` replaces `workflow_event_output`.

### Rules for interpreting a timeline

- Containers are identified by full name, because that is the only name the guard has. The short name is used for display.
- An entry belongs to the latest occurrence of its workflow in that container. A start or skip after a finished occurrence begins a new one, for example when a container restarts itself during the command.
- The first final state wins: completed, skipped, timed out or connection lost. Later ones are ignored, as is a late start or skip for a workflow that timed out before it began. The guard always times out after a lost connection, so this keeps that workflow as failed.
- A workflow is shown if it started a step, timed out, lost its connection, or was skipped and has steps defined. Container status uses shown workflows only.
- Unknown kinds of entry are ignored.

## Requirement mapping

| Requirement | Covered by |
|-------------|------------|
| R1 | `StateDirectoryAuditor.RecordExecutionEvent` appends `run_started` and `run_completed`; `ProjectControl` drains events first |
| R2 | Auditor records workflow events; new `TimedOutEvent` from `WorkflowGuard`; `ErrorEvent` recorded as `workflow_connection_lost` |
| R3 | Auditor records `StepStartedEvent` and `StepCompleteEvent` |
| R4 | `OccurredAt` on `BaseWorkflowEvent`, set immediately before publishing |
| R5 | `JSONLinesRepository.Append` opens, writes and syncs each entry |
| R6 | Auditor logs append errors and continues |
| R7 | `execution_event_history` uses `ExecutionEvent.Complete` |
| R8 | `domain.NewTimeline`; `container_list` |
| R9 | `domain.NewTimeline` groups by full container name |
| R10 | `ContainerTimeline.Status`; symbols in `container_list` |
| R11 | `container_timeline` empty state |
| R12 | `domain.NewTimeline` keeps the order in which workflows first appear |
| R13 | `domain.NewTimeline` calculates offsets from `run_started`; `container_timeline` formats them |
| R14 | `domain.NewTimeline` visibility rule; `HasSteps` on `SkippedEvent` |
| R15 | `WorkflowTimeline.Status`; first final state wins |
| R16 | Expanded state held per workflow in `container_timeline` |
| R17 | `container_timeline` step rendering and output loading |
| R18 | `StepTimeline.Finished`; `container_timeline` |
| R19 | `container_timeline` workflow heading |
| R20 | `JSONLinesRepository.Load` skips lines it cannot decode; `domain.NewTimeline` ignores unknown kinds |
| R21 | `container_list` key map |
| R22 | `container_timeline` key map |
| R23 | `container_timeline` passes scrolling keys to its viewport |
| R24 | `TimelineUnfocused` message |
| R25 | Scroll-to-selection in both models |
| R26 | No change to results or workflow order; existing tests |
| R27 | Auditor records only inside `RecordExecutionEvent`; history skips directories without `event.json` |

## Affected packages

**Recording**

- `host/app/wms/wf`: `OccurredAt`, `HasSteps`, `TimedOutEvent`.
- `host/app/wms`: `WorkflowRunner` builds the base event in one helper and takes a clock. `WorkflowGuard` and its factory take the event manager and a clock; the guard publishes `TimedOutEvent` when its timer expires. It derives the short name by removing the project prefix, as the orchestrator does.
- `host/app/audit`: `StateDirectoryAuditor` writes the timeline, and ignores events outside `RecordExecutionEvent`.
- `host/app`: `ProjectControl` calls `eventManager.Wait()` after each recorded callback, including failed ones. `ProjectControlFactory` wiring.
- `host/infra/grpc`: `AsynchronousServer` is created with `grpc.WaitForHandlers(true)`, so no handler publishes after `Stop` returns.
- `host/domain`: timeline entry, repository interface and interpreted timeline. Remove `ContainerStepMap`, `WorkflowStepLogMeta` and their repository interfaces.
- `host/infra/repository`: new `JSONLinesRepository`. `AppendFileStore.Append` creates the parent directory, which saving step meta did until now.

**Viewing** (`host/app/bubbletea`)

- `models/container_list`: new; replaces `models/workflow_event_tree`.
- `models/container_timeline`: new; replaces `models/workflow_event_output`.
- `models/execution_event_overview`, `views/workflow_log`: wiring. Pane sizes are unchanged.
- `models/execution_event_history`: "interrupted" status; skip records without `event.json`.
- `messages`: see below.

**Tests and documentation**

- `test/mocks`: a mock timeline repository. Existing mocks keep their interfaces.
- `CLAUDE.md`: the Events section, because the guard now also publishes.
- `.claude/rules/workflows.md`: the order of `WorkflowNames` is no longer the display order in `wflogs`.

## Interfaces / data changes

### Audit directory

```
.solo/audit_logs/<run>/
  event.json              unchanged
  events.jsonl            new
  <workflow>/<step>.out   unchanged, as are .stdout and .stderr
```

`<workflow>/container_step_map.meta.json` and `<workflow>/<step>.meta.json` are removed.

### Timeline entry

```go
type TimelineEntry struct {
	Time              time.Time         `json:"time"`
	Kind              TimelineEntryKind `json:"kind"`
	Service           string            `json:"service,omitempty"`
	Container         string            `json:"container,omitempty"`
	FullContainerName string            `json:"full_container_name,omitempty"`
	Workflow          string            `json:"workflow,omitempty"`
	HasSteps          *bool             `json:"has_steps,omitempty"`
	StepID            string            `json:"step_id,omitempty"`
	Name              string            `json:"name,omitempty"`
	Command           string            `json:"command,omitempty"`
	Arguments         []string          `json:"arguments,omitempty"`
	WorkingDirectory  string            `json:"working_directory,omitempty"`
	ExitCode          *uint8            `json:"exit_code,omitempty"`
	Successful        *bool             `json:"successful,omitempty"`
	Error             string            `json:"error,omitempty"`
}
```

Pointers distinguish "false" or "0" from "does not apply".

| Kind | Source |
|------|--------|
| `run_started`, `run_completed` | `RecordExecutionEvent` |
| `workflow_started` | `StartedEvent` |
| `workflow_completed` | `CompleteEvent` |
| `workflow_skipped` | `SkippedEvent` |
| `workflow_timed_out` | `TimedOutEvent` |
| `workflow_connection_lost` | `ErrorEvent` |
| `step_started`, `step_completed` | `StepStartedEvent`, `StepCompleteEvent` |

`run_started` is written once any confirmation has been answered, so offsets exclude time spent at the prompt.

### Repository

```go
type TimelineRepository interface {
	Append(filePath string, entry TimelineEntry) error
	Load(filePath string) ([]TimelineEntry, error)
}
```

It is implemented by `repository.JSONLinesRepository[TimelineEntry]`. `Load` returns no entries and no error when the file is missing. It must not limit line length, because a step's command can be long.

### Interpreted timeline

`domain.NewTimeline(entries []TimelineEntry) *Timeline` contains `ContainerTimeline`, `WorkflowTimeline` and `StepTimeline` values. Containers are sorted by name, as today. Offsets and durations are `time.Duration`.

### Messages

| Removed | Added |
|---------|-------|
| `WorkflowEventSelected` | `ContainerSelected`: run and container timeline; no container when there is nothing to list |
| `WorkflowEventOutputFocused` | `TimelineFocused` |
| `WorkflowEventOutputUnfocused` | `TimelineUnfocused` |

### Panes

```
 ✓ nginx-1  │ ▸ ✓ first_pre_execute_container   succeeded · 2 steps · +10.9s
 ✗ php-1    │ ▾ ✗ first_pre_execute_service     failed · 2 steps · +12.1s
 ✓ php-2    │     Clear project cache  +12.1s
            │     $ rm -rf var/cache/*  (path: /var/www/project, exit: 0, took 0.2s)
            │       (no output)
```

- Statuses use a symbol in the container list, and a symbol and a word in the timeline.
- Offsets have the form `+12.3s`, or `+1m12.3s` from one minute.
- `container_list` loads and interprets the timeline when a recorded command is highlighted, and discards a result that is no longer for the highlighted command.
- `container_timeline` loads the output of all the container's steps when a container is selected, as the output pane does today.
- `container_timeline` wraps lines itself, as `workflow_event_tree` does, instead of using the viewport's soft wrap. It then knows which line each heading is on.

## Test strategy

"Unit" tests use real files in a temporary directory where files are involved. "Mock" tests use the mocks in `test/mocks`. No automated test needs Docker, so checks that need it are manual.

| Acceptance criterion | Test type (unit / mock / e2e) | Location |
|----------------------|-------------------------------|----------|
| AC1 | mock, unit | `host/app/project_control_test.go` (each command is recorded and drained); `host/app/audit/state_directory_auditor_test.go` |
| AC2 | unit | `host/app/audit/state_directory_auditor_test.go` |
| AC3 | mock, unit | `host/app/wms/workflow_runner_test.go`; `host/app/audit/state_directory_auditor_test.go` |
| AC4 | mock | `host/app/wms/workflow_guard_test.go` |
| AC5 | mock | `host/app/wms/workflow_guard_test.go` |
| AC6 | mock, unit | `host/app/wms/workflow_runner_test.go`; `host/app/audit/state_directory_auditor_test.go` |
| AC7 | unit | `host/app/audit/state_directory_auditor_test.go` |
| AC8 | mock, unit | `host/app/wms/workflow_runner_test.go` (time comes from the clock when publishing); `host/app/audit/state_directory_auditor_test.go` (delayed delivery keeps that time) |
| AC9 | unit, e2e (manual) | `host/app/audit/state_directory_auditor_test.go` (the file is read during a run); `kill -9` during a sleeping step |
| AC10 | mock | `host/app/audit/state_directory_auditor_test.go` (append fails, callback result unchanged, error logged) |
| AC11 | unit | `bubbletea/models/execution_event_history/model_test.go` |
| AC12 | unit | `bubbletea/models/container_list/model_test.go` |
| AC13 | unit | `host/domain/timeline_test.go` |
| AC14 | unit | `host/domain/timeline_test.go` |
| AC15 | unit | `bubbletea/models/container_list/model_test.go` |
| AC16 | unit | `host/domain/timeline_test.go`; `bubbletea/models/execution_event_history/model_test.go` |
| AC17 | unit | `host/domain/timeline_test.go` |
| AC18 | unit | `bubbletea/models/execution_event_overview/model_test.go` |
| AC19 | unit | `host/domain/timeline_test.go` |
| AC20 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC21 | mock, unit | `host/app/wms/workflow_runner_test.go` (`HasSteps`); `host/domain/timeline_test.go` |
| AC22 | unit | `host/domain/timeline_test.go` |
| AC23 | unit | `host/domain/timeline_test.go` |
| AC24 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC25 | unit | `host/domain/timeline_test.go` (including the timeout that follows) |
| AC26 | unit | `host/domain/timeline_test.go` |
| AC27 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC28 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC29 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC30 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC31 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC32 | unit | `host/infra/repository/json_lines_repository_test.go`; `host/domain/timeline_test.go` |
| AC33 | unit | `bubbletea/views/workflow_log/view_test.go` |
| AC34 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC35 | unit | `bubbletea/models/container_timeline/model_test.go` |
| AC36 | unit | `bubbletea/models/container_list/model_test.go`; `bubbletea/models/container_timeline/model_test.go` |
| AC37 | mock, e2e (manual) | Existing `host/app/project_control_test.go` and `host/app/wms/workflow_runner_test.go`; the example project, before and after, with a passing and a failing step |
| AC38 | unit, e2e (manual) | `host/app/audit/state_directory_auditor_test.go` (nothing written outside a recorded command); `bubbletea/models/execution_event_history/model_test.go`; `solo clean --yes` on the example project |

`bubbletea/` is short for `host/app/bubbletea/`. All locations are under `internal/pkg/`.

A test in `host/infra/grpc` should also check that `Stop` waits for a running handler, because the order of the last entries depends on it.

## Risks / alternatives considered

### Risks

- **Stopping the server looks like a lost connection.** When Solo stops waiting for a container after a failure or timeout, that container can still be running a later workflow. Stopping the server ends it with an error, which is recorded as a lost connection. The container is already failed by then, so its status is right, but the later workflow is shown as failed too.
- **Some other failures are recorded as a lost connection.** If the entrypoint cannot start a command, for example because the working directory does not exist, it ends the connection. The error is recorded, but the host cannot tell the two apart.
- **`WaitForHandlers` is marked experimental in gRPC.** It is one server option and is pinned by `go.mod`. A handler that never returned would stop the command from ending; `Stop` cancels their streams, which is what they block on.
- **A completion can arrive just as the timer expires.** The command then reports a timeout while the timeline shows the workflow as completed. The window is very small, and handling it would complicate the "first final state wins" rule.
- **Entries still queued when Solo is killed are lost.** Delivery is asynchronous, so this is limited to the last moments before the kill.
- **A completely unwritable audit directory still fails the command**, because saving `event.json` already does. This is unchanged.

### Alternatives considered

- **Extend the existing meta files** with times and statuses. Rejected: the order across workflows would have to be reconstructed, and every new kind of event would need another file.
- **One JSON document per run**, rewritten for each event. Rejected: the cost grows with the run, whereas appending is constant and leaves earlier entries intact if Solo is killed.
- **Serialise the event structs directly.** Rejected: renaming a Go field would silently change the file format.
- **Store step output in the timeline.** Rejected: opening `wflogs` would read every step's output to list the containers.
- **Set times in the event manager.** Rejected: events are untyped there, so every event would need a wrapper and every subscriber a change.
- **Adapt the existing tree and output models.** Rejected: selection, expansion and the content of both panes all change, so little would remain.
- **Add a version number to the file.** Rejected for now: unknown kinds are already ignored, and a version can be added to `run_started` if a breaking change needs one.

### Existing problems found while planning

- **Fixed here, because AC38 needs it:** a `clean` that fails can leave an audit directory without `event.json`, and the list of commands dereferences the missing record.
- **Not fixed here, because R26 keeps the workflows that run unchanged:** `rebuild` reloads the project after `solo.yml` has been edited, but the workflow runner and guard keep the project they were created with. From reading the code, `rebuild` would therefore run the old steps until the next command. This needs confirming and its own bug fix.
