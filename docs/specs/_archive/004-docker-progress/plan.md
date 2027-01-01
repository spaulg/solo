# Plan: Docker progress

Spec: ./spec.md

## Approach

Solo already runs Compose with `--progress json` and publishes a `ComposeProgressEvent` for each message, but the messages are misread and nothing uses the events. This plan corrects the reading, then sends the events along the path that workflow events already take: `wf.NewTimelineEntry` turns an event into a `domain.TimelineEntry`, which the auditor appends to `events.jsonl` and `EventForwarder` sends to the live display. `domain.NewTimeline` interprets the entries for both, so the live display and `wflogs` match.

`domain.Timeline` gains the Docker actions of each container, and an orchestrator part holding the other actions, the orchestrator's name and Docker's errors. The container list shows that part as a new entry, and the timeline pane shows it when selected.

`OrchestratorFactory.Build` publishes the name of the orchestrator it detects, so the name is recorded and displayed in the same way. `solo clean` is run through `showProgress`, and stays unrecorded.

### How Docker's messages are read

Checked against Compose 5.8.1. `status` holds the state, and `text` the action:

| `status` | `text` | Meaning |
|----------|--------|---------|
| `Working` | `Building`, `Pulling`, `Creating`, `Recreate`, `Starting`, `Stopping`, `Removing` | The action began |
| `Done` | `Built`, `Pulled`, `Created`, `Recreated`, `Started`, `Stopped`, `Removed` | The action is done |
| `Warning` | A message | The resource's unfinished action is done, e.g. a pull that Docker replaces with a build |
| `Error` | A message | The resource's unfinished action has failed |

- A recreate is shown as a create, because R3 has no separate action for it.
- A line with `"error": true` is Docker's error message.
- `Warning` and `Error` do not name the action. If the resource has no unfinished action, they are ignored. That includes a failed health check, because the container has already started.
- Lines with a `parent_id` (image layers), `Running` (nothing was done), health check messages (`Waiting`, `Healthy`, `Exited`) and other lines are ignored.

## Requirement mapping

| Requirement / constraint | Covered by |
|--------------------------|------------|
| R1 | `wf.NewTimelineEntry`, `EventForwarder` (unchanged), `NewCleanSubCommand`, `ProjectControl.Clean` |
| R2 | `wf.NewTimelineEntry`, `StateDirectoryAuditor` (unchanged), `DockerOrchestrator.runComposeCommandWithProgress` reading every message |
| R3 | `ComposeProgress.ToEvent`, `ActionTimeline`, `container_timeline` rendering |
| R4 | `ContainerTimeline.Actions`, merged with workflows by offset in `container_timeline` |
| R5 | `containerRecord` and `timelineBuilder.build` in `timeline_builder.go` |
| R6 | `containerStatus` in `timeline_builder.go` |
| R7 | `OrchestratorTimeline`, `container_list`, `container_timeline` |
| R8 | `OrchestratorFailedEvent`, `OrchestratorTimeline.Errors` and its status |
| R9 | `container_list`, `container_timeline` |
| R10 | Status of `OrchestratorTimeline` |
| R11 | `OrchestratorDetectedEvent`, published by `OrchestratorFactory.Build` |
| C1 | `ComposeProgress.ToEvent` reads `Error` on a resource as a failed action. The general message becomes an `OrchestratorFailedEvent` |
| C2 | New fields are optional. Without them, `NewTimeline` returns the same workflows, and an orchestrator with no name or actions |
| C3 | Actions and workflows are each kept in recorded order, and merged by when they began |
| C4, C7 | `ComposeProgress` in `infra/container/progress/status.go`: reads `text`, not only `status` |
| C5 | `containerStatus` still returns failed first |
| C6 | `Clean` still does not use `record`, so the auditor ignores its events |
| C8 | `OrchestratorFactory.Build` names the orchestrator in the `switch` that selects it, where `docker` is the only case |
| C9 | `OrchestratorDetectedEvent` is recorded in `events.jsonl` |

## Changes to existing code

Paths are under `internal/pkg/`, unless they start with `cmd/`.

| Package or file | Change | Needed by | Also used by |
|-----------------|--------|-----------|--------------|
| `common/domain/container/progress/progress_action.go`, `progress_status.go` | Add the action `Pull` ("Pulling") and the status `Failed` | R3 | Nothing outside the progress packages |
| `host/infra/container/progress/status.go` | Read `text`, `parent_id`, `error` and `message`. Return no event for messages that are ignored. Remove a prefix only if it is the project name followed by `-` or `_`, so that container names match those of workflow events. Remove the old format's `Built` case (A1) | R3, R4, R8, C7 | Only `stream.go` |
| `host/infra/container/progress/events.go` | Add `OccurredAt` to `ComposeProgressEvent` | R4 | `WorkflowGuard` receives these events and ignores them |
| `host/infra/container/progress/stream.go` | Take a clock. Publish error messages. Allow lines longer than the scanner's 64 KB default | R4, R8 | Only `docker.go` |
| `host/infra/container/docker.go` | Read all messages before calling `Wait`, which closes the pipe and can lose the last ones, including the error. Publish the error output if `ServicesStatus` or `StartCommand` fails, e.g. when Docker is not running | R2, R8 | Tooling commands call `ServicesStatus`, but have no subscribers, so nothing changes. Returned values and errors stay the same |
| `host/infra/container/orchestrator_factory.go` | Publish `OrchestratorDetectedEvent` in `Build` | R11 | Tooling and `dump-compose-config` call it with no subscribers, so nothing changes |
| `host/app/wms/wf/timeline_entry.go` | Convert the three Docker events, in a separate function to stay within `gocyclo` | R1, R2 | The auditor and `EventForwarder`; workflow events convert as before |
| `host/domain/timeline_entry.go` | Add the kinds and fields listed under Interfaces / data changes | R2, R11 | The auditor and `JSONLinesRepository`; existing fields are unchanged |
| `host/domain/timeline.go`, `timeline_builder.go` | Add actions, their effect on status, and the orchestrator part. List a container that has actions or shown workflows | R4–R8, R10, R11 | Both displays; workflow rules are unchanged |
| `host/app/bubbletea/models/container_list` | Add the Orchestrator entry above `Containers`, with its status symbol after its name so that both names line up. `Containers` is still selected first | R7–R11 | `wflogs` and the live display |
| `host/app/bubbletea/models/container_timeline` | Show an action as a row that cannot be expanded. Show the orchestrator's actions, then its errors, or "Docker did nothing for this command" | R3, R4, R7–R9 | `wflogs` and the live display. Expanding, selection and scrolling of workflows stay the same |
| `host/app/project_control.go` | `Clean` waits for events to be delivered before it returns, as `record` does | R1 | Only the `clean` command |
| `cmd/solo/subcommand/clean.go` | Run `Clean(true)` through `showProgress` | R1 | None |

## New code

No new packages, interfaces or dependencies.

| New item | Needed by | Why existing code is not enough |
|----------|-----------|---------------------------------|
| `progress.OrchestratorDetectedEvent` | R11 | No event carries the orchestrator's name |
| `progress.OrchestratorFailedEvent` | R8 | `ComposeProgressEvent` describes one resource; an error has none (C1) |
| `domain.ActionTimeline`, `domain.ActionStatus` | R3 | `WorkflowTimeline` and `WorkflowStatus` have steps and statuses that do not apply |
| `domain.OrchestratorTimeline` | R7 | `ContainerTimeline` has no errors, and its names and workflows do not apply |
| `messages.OrchestratorSelected` | R7 | `ContainerSelected` without a container already means that there are none |

## Interfaces / data changes

`events.jsonl` is Solo's internal state, not a file that users edit. The change only adds to it: older versions of Solo ignore the new kinds, and old files load as before.

- New kinds: `orchestrator_detected`, `orchestrator_failed`, `action_started`, `action_completed`, `action_failed`
- New optional fields: `orchestrator`, `resource_type`, `resource`, `action`
- Container actions use the existing `container` and `full_container_name` fields. Errors use the existing `error` field.
- When an action begins again while unfinished, it is the same action. When it begins again after it is done or has failed, it is a new one.

No change to the gRPC protocol, `solo.yml` or `solo-config.yml`.

## Test strategy

Unit tests go in the existing test file of each package, except for the new `docker_test.go`. It runs a small script in place of the Docker binary, which `NewDockerOrchestrator` already takes as a path.

| Acceptance criterion | Type | Location, or manual check number |
|----------------------|------|----------------------------------|
| AC1 | unit | `workflow_progress/view_test.go`: an unfinished build shows as in progress |
| AC1 | manual | M1 |
| AC2 | unit | `project_control_test.go`: `Clean` delivers all events, on success and on failure |
| AC2 | manual | M2 |
| AC3, AC15, AC20 | unit | `container_list/model_test.go` and `container_timeline/model_test.go`, with entries that have no Docker kinds |
| AC4 | unit | `workflow_progress/view_test.go`: extend `TestView_MatchesRecordedCommand`; `infra/container/docker_test.go`: every message is published, including the last |
| AC5, AC6, AC22 | unit | `infra/container/progress/status_test.go`: each message in the table above, and that health check messages are ignored; `domain/timeline_test.go`: one action, updated; `container_timeline/model_test.go`: how each state is shown |
| AC7 | unit | `container_timeline/model_test.go` |
| AC7 | manual | M1 |
| AC8, AC9, AC10, AC17, AC23 | unit | `domain/timeline_test.go`, including that a failed health check does not mark its container as failed |
| AC11 | unit | `container_timeline/model_test.go` |
| AC12, AC16 | unit | `container_list/model_test.go` |
| AC13, AC14 | unit | `domain/timeline_test.go`, `container_timeline/model_test.go`; `infra/container/docker_test.go`: errors from Compose, `ServicesStatus` and `StartCommand` are published |
| AC13, AC14 | manual | M3 |
| AC18, AC19 | unit | `infra/container/orchestrator_factory_test.go`, `audit/state_directory_auditor_test.go`, `container_list/model_test.go` |
| AC21 | unit | `infra/container/orchestrator_factory_test.go`: no event is published; `container_list/model_test.go`: the plain name |

`status_test.go` uses the old message format, and must be rewritten for the new one. Tests that check the exact list, or that the selection stops at `Containers`, must allow for the new entry.

### Manual checks

M1 and M2 use the repository's own `solo.yml`.

- M1 (AC1, AC7)
    - Why manual: needs a real build and container start.
    - Steps: run `solo destroy --yes`, remove the project's built images, then run `solo start`. Select the Orchestrator entry during the build, and a container with a `pre_execute_container` workflow afterwards.
    - Expected: the build shows as in progress, then done. The container shows create, start and the workflow in that order.
- M2 (AC2)
    - Why manual: needs running containers and a real terminal.
    - Steps: with the project running, run each of `solo stop`, `restart`, `rebuild`, `destroy` and `clean`, starting the project again when needed. `clean` deletes the recorded logs, so run it last.
    - Expected: each shows "Stopping" for every container, then done. `clean` stays open until Ctrl+C.
- M3 (AC13, AC14)
    - Why manual: needs a real failed build.
    - Steps: in a temporary project, add a service whose Dockerfile has `RUN exit 3`, and run `solo start`. Then open the command in `solo wflogs`.
    - Expected: both displays mark `Orchestrator (Docker)` as failed, and show Docker's build error when it is selected.

## Documentation to update

- `CLAUDE.md`, Events: the publishers are listed without `OrchestratorFactory`.
- `.claude/rules/cli-commands.md`: says that `clean` does not use `showProgress`.

## Risks

- Docker does not mark an image as failed when its build fails, so the build stays "in progress". The Orchestrator entry is marked as failed, and shows the error.
- If Docker cannot pull an image and builds it instead, the pull is shown as done, because Docker reports only a warning.
- The container list takes 20% of the terminal's width, so `Orchestrator (Docker)` wraps on narrow terminals. The list already supports wrapped names.
- A later Compose version could change its messages again. Unknown messages are ignored, so actions would be missing but commands would still work.

## Alternatives considered

- **Record the orchestrator in `event.json`:** the live display does not read that file, so it would need a second route.
- **Treat Docker actions as workflows:** they have no steps, and would need exceptions wherever workflows are handled.
- **Combine actions and workflows into one list in `ContainerTimeline`:** more accurate if times are equal, but changes every user of `Workflows`.
