# Tasks: Docker progress

Spec: ./spec.md · Plan: ./plan.md

## Tasks

In the order they must be done. Paths are under `internal/pkg/host/`, unless they start with `internal/` or `cmd/`.

### Read and publish Docker's messages

- [x] T1 (AC5, AC6, AC22): Rewrite the tests for reading Docker's messages, using the Compose 5.8.1 format (fails until T2)
    - Cover: each message in the plan's table; ignored messages, including health checks and image layers; and names that only partly match the project name
    - Files: `infra/container/progress/status_test.go`, `infra/container/progress/status.go` (new fields only), `internal/pkg/common/domain/container/progress/progress_action_test.go`, `progress_action.go` and `progress_status.go` in the same folder (`Pull` and `Failed` constants only)
    - Done when: the tests compile, and fail because the action is read from `status`
- [x] T2 (AC5, AC6, AC22): Read the action from `text` and the state from `status`, as in the plan's table
    - Files: `infra/container/progress/status.go`, `internal/pkg/common/domain/container/progress/progress_action.go`
    - Done when: the tests from T1 pass
- [x] T3 (AC4, AC13): Write failing tests for publishing Docker's messages and errors, with a script in place of the Docker binary (fails until T4)
    - Cover: every message is published with its time, including the last and one over 64 KB; errors from Compose, `ServicesStatus` and `StartCommand` are published; returned errors are unchanged
    - Files: `infra/container/docker_test.go` (new), `infra/container/progress/events.go` (`OccurredAt` and `OrchestratorFailedEvent`)
    - Done when: the tests compile, and fail because no error event is published
- [x] T4 (AC4, AC13): Publish every message and error from Docker
    - Files: `infra/container/progress/stream.go`, `infra/container/docker.go`
    - Done when: the tests from T3 pass
- [x] T5 (AC18, AC21): Write failing tests that `Build` publishes the orchestrator's name, and publishes nothing if none is found (fails until T6)
    - Files: `infra/container/orchestrator_factory_test.go`, `infra/container/progress/events.go` (`OrchestratorDetectedEvent`)
    - Done when: the tests compile, and the first fails because nothing is published
- [x] T6 (AC18, AC21): Publish `OrchestratorDetectedEvent` from `Build`
    - Files: `infra/container/orchestrator_factory.go`
    - Done when: the tests from T5 pass

### Interpret the timeline

- [x] T7 (AC5, AC6, AC8, AC9, AC10, AC22, AC23): Write failing tests for the Docker actions of containers (fails until T8)
    - Cover: one action updated in place; an action repeated after it ended; an unnamed failure with no unfinished action, as for a failed health check; a container with only actions; and each container status
    - Files: `domain/timeline_test.go`, `domain/timeline_entry.go` (action kinds and fields), `domain/timeline.go` (`ActionTimeline`, `ActionStatus`, `ContainerTimeline.Actions`)
    - Done when: the tests compile, and fail because containers have no actions
- [x] T8 (AC5, AC6, AC8, AC9, AC10, AC22, AC23): Add the Docker actions of containers to the timeline
    - Files: `domain/timeline_builder.go`
    - Done when: the tests from T7 pass, and the existing workflow tests pass unchanged
- [x] T9 (AC13, AC14, AC17, AC18, AC20): Write failing tests for the orchestrator's part of the timeline (fails until T10)
    - Cover: its name, or none if not recorded; network, volume and image actions; errors; and each status
    - Files: `domain/timeline_test.go`, `domain/timeline_entry.go` (orchestrator kinds and field), `domain/timeline.go` (`OrchestratorTimeline`)
    - Done when: the tests compile, and fail because the orchestrator's part is empty
- [x] T10 (AC13, AC14, AC17, AC18, AC20): Add the orchestrator's part to the timeline
    - Files: `domain/timeline_builder.go`
    - Done when: the tests from T9 pass

### Show it

- [x] T11 (AC5, AC6, AC7, AC22): Write failing tests for showing Docker actions in a container's timeline (fails until T12)
    - Cover: each state, order among workflows, and that an action cannot be expanded, both live and recorded
    - Files: `app/bubbletea/models/container_timeline/model_test.go`
    - Done when: the tests compile, and fail because no actions are shown
- [x] T12 (AC3, AC5, AC6, AC7, AC22): Show Docker actions in a container's timeline
    - Files: `model.go`, `render.go` and `types.go` in `app/bubbletea/models/container_timeline/`
    - Done when: the tests from T11 pass, and the existing tests of timelines without actions pass unchanged (AC3)
- [x] T13 (AC11, AC13, AC15): Write failing tests for showing the orchestrator in the timeline pane (fails until T14)
    - Cover: network, volume and image actions; errors, including scrolling a long one with no actions; the message when there is nothing to show; and that it stays shown when a live command ends without workflows
    - Files: `app/bubbletea/models/container_timeline/model_test.go`, `app/bubbletea/messages/container_selected.go` (`OrchestratorSelected`)
    - Done when: the tests compile, and fail because the orchestrator is not shown
- [x] T14 (AC11, AC13, AC15): Show the orchestrator in the timeline pane
    - Files: `model.go`, `render.go` and `types.go` in `app/bubbletea/models/container_timeline/`
    - Done when: the tests from T13 pass
- [x] T15 (AC3, AC12, AC14, AC15, AC16, AC17, AC18, AC19, AC20, AC21): Write failing tests for the Orchestrator entry, and update the existing tests of the exact list and its ends (fails until T16)
    - Cover: position, both names, each status, selecting it live and recorded, and that `Containers` is still selected first
    - Files: `app/bubbletea/models/container_list/model_test.go`
    - Done when: the tests compile, and fail because the entry is not listed
- [x] T16 (AC3, AC12, AC14, AC15, AC16, AC17, AC18, AC19, AC20, AC21): Add the Orchestrator entry to the container list
    - Files: `app/bubbletea/models/container_list/model.go`
    - Done when: the tests from T15 pass, and the existing tests in `views/workflow_log`, `views/workflow_progress` and `execution_event_overview` pass

### Connect it to the commands

- [x] T17 (AC1, AC4, AC18, AC19): Write failing tests that Docker events are recorded and displayed (fails until T18)
    - Cover: an unfinished build shows as in progress; the live display matches the recorded command, by extending `TestView_MatchesRecordedCommand`; and the orchestrator's name is recorded
    - Files: `app/bubbletea/views/workflow_progress/view_test.go`, `app/audit/state_directory_auditor_test.go`
    - Done when: the tests compile, and fail because Docker events have no timeline entry
- [x] T18 (AC1, AC4, AC18, AC19): Convert the three Docker events to timeline entries
    - Files: `app/wms/wf/timeline_entry.go`
    - Done when: the tests from T17 pass
- [x] T19 (AC2): Write failing tests that `Clean` delivers all events before it returns, on success and on failure (fails until T20)
    - Files: `app/project_control_test.go`
    - Done when: the tests compile, and fail because events are not drained last
- [x] T20 (AC2): Make `Clean` wait for events to be delivered, without recording it
    - Files: `app/project_control.go`
    - Done when: the tests from T19 pass
- [x] T21 (AC2): Run `solo clean` through `showProgress`
    - Files: `cmd/solo/subcommand/clean.go`
    - Done when: the code compiles, and `clean` passes `Clean(true)` to `showProgress`. M2 checks the result

### Finish

- [x] T22: Update the documentation listed in the plan
    - Files: `CLAUDE.md`, `.claude/rules/cli-commands.md`
    - Done when: both statements listed in the plan are correct
- [x] T23: Run `make lint` and `make test`
    - Done when: both pass

## Manual checks

The plan has the steps and expected results. The owner runs these after the last task, and only the owner can confirm them.

- [ ] M1 (AC1, AC7): A real image build and container start
- [ ] M2 (AC2): `stop`, `restart`, `rebuild`, `destroy` and `clean`
- [ ] M3 (AC13, AC14): A failed image build
