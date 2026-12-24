# Plan: Workflow progress display

Spec: ./spec.md

## Approach

The display is the lower half of the existing `wflogs` screen, kept up to date while a command runs. It reuses the `wflogs` overview pane (workflow tree and step output), heading, layout manager, focus handling, messages, key maps and styles. The only new view is a thin one that puts the heading above the overview.

The existing panes gain live behaviour through functional options, used where the display and `wflogs` need to differ. Improvements that suit both, such as scrolling the tree, apply to both.

The command itself runs as a `tea.Cmd` returned from the view's `Init`, so Bubble Tea's own message loop connects the two:

1. A subcommand passes its `ProjectControl` call to `showProgress`, a small helper in `cmd/solo/subcommand`. If stdin or stdout is not a terminal, the helper calls it directly and does nothing else. Otherwise it creates the view and runs the program, as `wflogs` does.
2. `Init` returns a batch: the panes' own `Init` commands, one command that subscribes to the event manager and runs the `ProjectControl` call, and one that waits for the next event.
3. Events reach the view through a queue. The waiting command waits for an event, then returns it in one message with any others that are ready. `Update` handles them in order and returns the command again, so a burst of events is one update. Consecutive output from the same step is joined before it reaches the panes.
4. `ProjectControl` publishes an event naming the containers it will wait for, as soon as it knows them. Until one arrives that has containers, the view renders nothing and does not switch to the full screen. If the work finishes first, the view quits (R20).
5. `Update` applies each event to the view's progress state, which holds the state of each workflow, container and step, and is the source of the closing summary. It passes the resulting messages straight to the panes. It does not return them as commands, because a batch does not keep their order.
6. When the call returns, the same command waits for remaining events to be delivered, unsubscribes, releases the project lock, and puts the result on the queue behind them. The view shows the result and waits for the user to close it.
7. After the program ends, the helper prints the summary and returns the call's error unchanged.

State held in memory is limited to the state of each workflow and container, each step's command, result and output length, and the output of the one selected entry. Output for other entries is dropped by the display when it arrives, because the auditor has recorded it.

**Prerequisites (done):** the entrypoint streams output while a step runs (`de8c647`), without which AC6 could not pass; and `workflow_event_tree` scrolls to keep the selected row visible, for `wflogs` as well as this display (AC22).

### Changes to the existing panes

`workflow_event_tree`:

- Selection is held by workflow and container name instead of by index, so an entry added above does not move it. This is an internal change with the same behaviour in `wflogs`.
- Live options: the execution event name to use, and Esc disabled in the key map.
- New messages add or update an entry and its state, and set the waiting containers. Entries without a state render exactly as they do now.
- Ordering is unchanged: workflows follow their definition order in `wms.WorkflowNames`, where `pre_stop_container` and `pre_destroy_container` now come first (already done, and applies to `wflogs` too), and containers are ordered as the tree already orders them.
- In live mode the first entry is selected as soon as it appears, using the existing first-row selection.

`workflow_event_output`:

- Step headers and output are rendered as they are now. In `wflogs` everything still comes from the recorded files.
- Live option: step headers come from step started and completed messages, so a running step is shown, marked as running, and gains its exit code when it finishes.
- Live option: output for the selected entry is appended to the view as each output event arrives. There is no polling.
- Live option: only the selected entry's output is held in memory. When the selection changes, the previous entry's output is discarded, the new entry's recorded output is read from disk, and events are appended from then on. This happens on every change, including going back to an earlier entry. An entry with no output yet, such as the one pre-selected at the start, has nothing to read.
- Live option: new content keeps the end in view until the user scrolls, then keeps the scroll position. `wflogs` still opens at the top.

**Joining recorded output to events.** The auditor and the display receive the same events in the same order, but at different times, so a file may be slightly ahead of or behind the display when it is read. The recorded file for a step is exactly its output events joined together (stderr then stdout for each event), so each output message carries its byte position within the step:

- Messages that arrive while the file is being read are held, then appended.
- Any part of a message that is already in the file is skipped, so nothing is shown twice.
- If the file is shorter than the output already announced for that step, the auditor has not caught up. The read is retried after a short delay, for up to one second, then what is there is shown.

`execution_event_overview` passes these options to its two panes. When live, it gives the tree 35% of the width instead of 20%, to fit the state shown beside each container. `heading` gains a message that changes its text.

### Behaviour worth reviewing

- **Entries** are created by the first `StepStartedEvent`, `ErrorEvent`, `TimeoutEvent` or failed `CompleteEvent` for a workflow and container, so skipped and empty workflows never appear. Waiting containers are listed, unselectable, in a "waiting" group below the workflows until their first event arrives. Pressing Down on the last entry scrolls to any that do not fit, and Up scrolls back before moving the selection.
- **Failed is final:** a completion that arrives after a timeout does not change the state. An `ErrorEvent` is shown at once, and a later timeout does not replace its reason.
- **Warnings:** the workflow decides. A failed or timed-out `pre_stop_container` or `pre_destroy_container` is a warning; any other is a failure. The overall result is derived from the work's error and these warnings.
- **Cleanup key** is `c`, which neither the tree nor the output pane uses.
- **Heading** is the single place for command, overall result and key hints, which keeps the `wflogs` layout.
- **Ctrl+C while working or paused:** in raw mode Ctrl+C is a key press, so `docker compose` no longer receives the interrupt it gets today, and Bubble Tea does not stop a running `tea.Cmd` when it exits. The view returns `tea.Interrupt`. Once the terminal is restored and the summary printed, the helper sends SIGINT to its own process group. That ends Solo and its child processes as Ctrl+C does now. Permission for cleanup is never given in this case, so nothing is deleted.
- **Any other exit before the work has finished** is treated the same way. Bubble Tea turns SIGTERM into a normal quit with no error, so the helper checks whether the work finished instead of relying on the error.
- **If the display cannot start, or fails while open,** the helper logs a warning and lets the command finish without it. The `ProjectControl` call is wrapped in `sync.OnceValue`, so calling it again starts it if `Init` never did, or waits for the one already running. The view stops accepting events, so publishing cannot block, and permits cleanup, so `clean` cannot hang.
- **Raw mode starts with the command,** a little before the display appears. Ctrl+C is handled in the same way throughout.

## Requirement mapping

| Requirement | Covered by |
|-------------|------------|
| R1 | `showProgress` in the six subcommands; `terminal.IsInteractive`; command run from the view's `Init` |
| R2 | `views/workflow_progress`: existing `heading` above the existing `execution_event_overview` |
| R3 | Progress state in `views/workflow_progress` decides which entries exist; existing `wms.WorkflowNames` order in `workflow_event_tree` |
| R4 | `ContainersAwaitedEvent`; waiting group in `workflow_event_tree` |
| R5 | Symbol and word for each state in `workflow_event_tree` |
| R6 | Existing `workflow_event_output` rendering; steps and output appended from events |
| R7 | State changes and output sent to the display on arrival |
| R8 | One tree for the whole command, so every workflow stays available to view |
| R9 | Same panes and key maps as `wflogs`; Esc disabled in the live tree |
| R10 | First-row selection and selection by name in the tree; follow mode in the output pane |
| R11 | `tea.Interrupt` from the view; process group interrupt in `showProgress` |
| R12 | Progress state from `StepCompleteEvent`, `CompleteEvent` and `ErrorEvent` |
| R13 | New `wf.TimeoutEvent`, published by `WorkflowGuard` |
| R14 | The view stays open after the work's result arrives; output of an entry selected later is read once from the audit log files |
| R15 | Error returned unchanged by `showProgress`; new `CliContext.Unlock`, called by the `Init` command when the work ends |
| R16 | Summary rendered from the progress state, printed after the display closes; Bubble Tea terminal restore |
| R17 | No change to auditor records; `RecordExecutionEvent` still wraps only the work |
| R18 | Existing `tea.WindowSizeMsg` and `layout.Manager` handling; existing tree scrolling |
| R19 | `showProgress` is called from `RunE`, after the `PreRunE` prompt |
| R20 | The view renders nothing until a `ContainersAwaitedEvent` with containers, and quits if the work finishes first |
| R21 | `terminal.IsInteractive` check in `showProgress`, before any program is created |
| R22 | Warnings by workflow name in the progress state |
| R23 | `awaitCleanup` in `ProjectControl.Clean`; paused state in the view |
| R24 | Cleaning state in the view, which closes itself when the work ends |

## Affected packages

| Package | Change |
|---------|--------|
| `internal/pkg/host/app/bubbletea/views/workflow_progress` (new) | Heading above the overview; `Init` command that runs the work; event queue; progress state; run state (working, awaiting cleanup, cleaning, finished); Ctrl+C and cleanup keys; summary |
| `internal/pkg/host/app/bubbletea/models/workflow_event_tree` | Selection by name; live options and messages |
| `internal/pkg/host/app/bubbletea/models/workflow_event_output` | Live options: steps and output from messages, joined to recorded output; follow mode |
| `internal/pkg/host/app/bubbletea/models/execution_event_overview` | Passes options to its panes |
| `internal/pkg/host/app/bubbletea/components/heading` | Message to change the text |
| `internal/pkg/host/app/bubbletea/messages` | Messages for entry state, steps, step output, waiting containers and run state; existing messages reused for selection and focus |
| `internal/pkg/host/app/wms`, `wms/wf` | `TimeoutEvent`; guard and its factory take `events.Manager` |
| `internal/pkg/host/app` | `ProjectControl` publishes `ContainersAwaitedEvent`; `Clean` takes `awaitCleanup` |
| `internal/pkg/host/app/context` | `Unlock`, `ExecutionName` |
| `internal/pkg/host/app/audit` | Uses `ExecutionName` for its directory; same value as today |
| `internal/pkg/host/infra/terminal` (new) | Terminal detection, process group interrupt, holding third-party log output |
| `cmd/solo/subcommand` | `start`, `stop`, `restart`, `destroy`, `rebuild`, `clean` use the new `showProgress` helper (`progress.go`) |
| `Makefile` | `make test` and `make citest` also cover `./cmd/...`, so that the `showProgress` tests run |
| `test/mocks` | Updated guard factory |
| `go.mod` | `github.com/charmbracelet/x/term` changes from indirect to direct; no version change |

## Interfaces / data changes

No change to the gRPC protocol, `solo.yml`, configuration or files under `.solo/`.

```go
// wms/wf
type ContainersAwaitedEvent struct {
	FullContainerNames []string
}

type TimeoutEvent struct {
	FullContainerName string
	WorkflowName      workflowcommon.WorkflowName
}

// app: awaitCleanup returns once cleanup may start
func (t *ProjectControl) Clean(purgeStateDirectory bool, awaitCleanup func()) error

// views/workflow_progress: commands other than clean ignore awaitCleanup
type Work func(awaitCleanup func()) error

func NewView(soloCtx *context.CliContext, eventManager events.Manager, title string, work Work, options ...Option) View

func (t View) Finished() bool  // whether the work's result has arrived
func (t View) Err() error      // the work's error, once finished
func (t View) Summary() string // empty if no containers were awaited

// cmd/solo/subcommand
func showProgress(soloCtx *context.CliContext, title string, work workflow_progress.Work, options ...workflow_progress.Option) error

// app/context
func (t *CliContext) Unlock() error
func (t *CliContext) ExecutionName() string // audit log directory name for this run

// bubbletea/messages
type WorkflowContainerState int // Unknown (wflogs), Running, Succeeded, Failed, Warning

type WorkflowContainerUpdated struct {
	WorkflowName  string
	ContainerName string
	State         WorkflowContainerState
	Detail        string // e.g. "exit 2" or "timed out"
}

type WorkflowStepUpdated struct { // step started or completed
	WorkflowName     string
	ContainerName    string
	StepID           string
	Command          string
	Arguments        []string
	WorkingDirectory string
	ExitCode         *uint8 // nil while running
}

type WorkflowStepOutput struct {
	WorkflowName  string
	ContainerName string
	StepID        string
	Offset        int64 // position of Output in the step's recorded output
	Output        string
}

type WaitingContainersChanged struct {
	ContainerNames []string
}
```

`awaitCleanup` puts a request on the event queue, behind the events before it, and blocks until the view permits it. The view permits it at once if nothing has been displayed or `--yes` was given, and otherwise when the user presses `c`. Without a terminal, `showProgress` passes a function that returns at once.

`showProgress` is a thin function over one that takes the terminal check, interrupt, output writer and Bubble Tea program options, so it can be tested without a terminal.

## Test strategy

Unit tests drive the Bubble Tea models directly and compare rendered views with golden files. `Init` is tested by running the commands it returns. Mock tests cover `showProgress` and `ProjectControl`. No automated test may need Docker, so criteria that depend on a real terminal or containers also have a manual check against the example project, listed as "manual".

In the table, "view" is `views/workflow_progress`, "state" is the progress state in that package, and "helper" is `showProgress` in `cmd/solo/subcommand`.

| Acceptance criterion | Test type (unit / mock / e2e) | Location |
|----------------------|-------------------------------|----------|
| AC1 | unit (golden) | view |
| AC2 | unit | state; `workflow_event_tree` |
| AC3 | unit | state |
| AC4 | unit | state; `workflow_event_tree` |
| AC5 | unit (golden, styles stripped) | `workflow_event_tree` |
| AC6 | unit; manual | `entrypoint/app/workflow` (already written); `workflow_event_output` |
| AC7 | unit | `workflow_event_output` |
| AC8 | unit, mock | view; `project_control_test.go` for `ContainersAwaitedEvent` |
| AC9 | unit | `workflow_event_tree`; `workflow_event_output` |
| AC10 | unit | `workflow_event_tree`; `workflow_event_output` |
| AC11 | unit | `workflow_event_tree`; `workflow_event_output` |
| AC12 | mock; manual | helper (interrupt called, summary printed); terminal state by hand |
| AC13 | unit | state; view |
| AC14 | unit | `wms/workflow_guard_test.go`; state |
| AC15 | unit, mock | view; helper |
| AC16 | unit, mock | view; `project_control_test.go` (state directory present while cleanup is not permitted) |
| AC17 | mock | helper (error returned unchanged) |
| AC18 | unit, mock | `context` (`Unlock`, then a second lock succeeds); view (`Init` command unlocks before the result arrives) |
| AC19 | unit (golden); manual | view (summary); terminal state by hand |
| AC20 | unit, mock; manual | Tests of the existing panes, written before they change; existing `project_control_test.go` cases; compare `wflogs` by hand |
| AC21 | mock | view (the result arrives only after the work, including its audit record, has returned) |
| AC22 | unit (golden) | `workflow_event_tree`; view |
| AC23 | manual | `destroy`, `rebuild`, `clean` |
| AC24 | mock | `project_control_test.go` (no `ContainersAwaitedEvent`); view (renders nothing, then quits) |
| AC25 | mock; manual | helper (nothing written); redirect each command to a file |
| AC26 | mock | helper, `infra/terminal` |
| AC27 | unit | state; view; view (summary); guard tests in `internal/pkg/host/app` |
| AC28 | unit | As AC27 |
| AC29 | unit | `wms/workflow_guard_test.go`; state; view (summary) |
| AC30 | unit, mock | view; helper; `project_control_test.go` |
| AC31 | mock; manual | view (cleanup never permitted); helper (interrupt called) |
| AC32 | mock | `project_control_test.go` (`awaitCleanup` not called, nothing deleted) |
| AC33 | mock | helper, `project_control_test.go` |
| AC34 | unit | view |

`workflow_event_tree` only has tests for scrolling, and `execution_event_overview` has none. Because `wflogs` must keep working, tests of their current behaviour come before any further edit to them.

`stopGuard` and `destroyGuard` have no direct tests today. AC27 to AC29 rely on them, so those tests are part of this work: success, workflow failure, and launch failure.

## Risks / alternatives considered

Risks:

- **Third-party log lines during `rebuild`.** It reloads the project while the display is open, and the compose library and `domain/compose/project.go` write warnings to stderr through `logrus`. That would corrupt the screen. `infra/terminal` will hold this output while the display is open and write it to stderr afterwards. This needs one new use of `logrus`, which the Go conventions rule out. The exception is agreed for this one place only.
- **A slow display could slow the command,** because the event manager's `Publish` blocks when a subscriber's queue is full, and output now passes through the display. Handling a message for an unselected entry only updates its length, and appending tidies only the new text. Sending stops blocking once the program ends. `Update` does no file access.
- **Changing shared panes could change `wflogs`.** Shared changes are allowed, but should be deliberate: tests of the current behaviour are written first, and a later task that changes one must say why.
- **Repeated or missing output where recorded and live output join.** The byte positions above prevent this, and tests cover a file that is ahead of, behind and level with the display, including a message split across the join.
- **Another Solo command may delete the output** once the lock is released, for example `clean` in a second terminal. The selected entry stays readable. Selecting another shows a message instead of failing.
- **Very large output for one entry** is held in memory while selected. This is the same as `wflogs`.
- **Existing `ProjectControl` tests** use a strict event manager mock, so they need expectations for the new event.

Alternatives rejected:

- **Separate tree and output panes for the display.** An earlier version of this plan proposed them. They would duplicate navigation, rendering and loading that the `wflogs` panes already have, and the two screens would drift apart.
- **Reading the recorded files repeatedly while a step runs.** An earlier version of this plan reloaded the selected entry four times a second, reading its whole output again each time. The events already carry the new output.
- **Keeping every entry's output in memory,** so files are never read. R14 rules this out: a run can produce far more output than the user looks at.
- **Calling a progress interface from `ProjectControl` and `WorkflowGuard`.** Workflow progress already flows through the event manager, and a second channel would need its own ordering rules.
- **A separate runner and tracker** that start the command, subscribe to events and push messages into the program. An earlier version of this plan proposed them. `tea.Cmd` already runs background work and returns its result to the view, so they would duplicate Bubble Tea.
- **Showing the full-screen display immediately.** It would flash an empty screen when there is nothing to do, which R20 forbids. The program starts at once, but shows nothing until there are containers to wait for.
- **Leaving the summary as the view's final render.** Bubble Tea cuts it to the height of the terminal, and does not render it after an interrupt.
- **Returning an error on Ctrl+C.** Solo would exit but could leave `docker compose` running, unlike today.
