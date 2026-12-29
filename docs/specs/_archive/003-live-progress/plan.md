# Plan: Live progress for lifecycle commands

Spec: ./spec.md

## Approach

**Following progress.** The display is driven by events, for every container. A new subscriber, `EventForwarder`,
converts each event to a Bubble Tea message and passes it to the program with `program.Send()`. It is added before the
command starts, so it receives every event. No files are read, nothing is polled, and nothing new is recorded.

**Start time.** All times in a timeline are measured from the start of the command, which is not sent as an event. The
view takes the current time just before it runs the command, and sends it as the first timeline entry.

**Keeping events apart from the display.** The panes know only messages and `domain` types. The subscriber does not
know what is shown or selected.

**Reusing the panes (C1).** `execution_event_overview` and its two sub models, `container_list` and
`container_timeline`, are used directly. Each gets an option, `WithLiveUpdates()`, which makes it build its content from
messages instead of files. Both still use `domain.NewTimeline` and draw in the same way. `wflogs` does not set it.

**The root entry.** It is a normal part of `container_list`, so `wflogs` shows it too, and both displays share the same
selection code.

**The display.** A new view, `workflow_progress`, puts the existing heading component above
`execution_event_overview`. The heading is always `Workflow Progress`, as it is always `Workflow Logs` in `wflogs`.

**Running the command.** The view is given the existing `ProjectControl` method, and its `Init` returns a `tea.Cmd` that
runs it. The command therefore starts only once the display is open, and Bubble Tea restores the terminal if the command
panics. When the method returns, a message marks the command as ended and carries its error, which the view keeps.

**Starting the display.** The five commands start the display in `RunE`, as `wflog.go` does. They share one small
function, `showProgress`, in `cmd/solo/subcommand/progress.go`. It creates the program, subscribes the
`EventForwarder`, runs the program and returns the error that the view kept. `Execute` prints that error and sets the
exit code as it does now.

**Interrupting.** The display puts the terminal in raw mode, so Ctrl+C arrives as a key and not as a signal. If the
command has ended, the view returns `tea.Quit`. If not, it returns `tea.Interrupt`, which closes the display and makes
the program return `tea.ErrInterrupted`. Only for that error, `showProgress` sends SIGINT to Solo's process group, as
the terminal does today, and waits for Solo's child processes to exit. It then returns an error, so Solo exits with 1.

## Requirement mapping

| Requirement / constraint | Covered by |
|--------------------------|------------|
| R1                       | `workflow_progress.View` runs the command; `start.go`, `stop.go`, `restart.go`, `destroy.go` and `rebuild.go` show it from `RunE`. Confirmation stays in `PreRunE`, which runs first |
| R2                       | `execution_event_overview.Model` with `container_list` and `container_timeline`; `domain.NewTimeline` for the rules |
| R3                       | `workflow_progress.View` leaves out `execution_event_history`; in live mode `container_list` ignores escape |
| R5                       | `container_list`, for both displays: a `selectedIndex` of -1 is the root entry once the list has been entered, and nothing before that. In live mode the list is entered from the start |
| R6                       | `EventForwarder` sends new `messages.TimelineEntryReceived` and `messages.StepOutputReceived` for every container. In live mode, `container_list` and `container_timeline` update when they receive them |
| R7                       | `container_list` finds the selected container again by `FullName`; `container_timeline` matches workflows by name and offset |
| R8                       | In live mode, `container_timeline` states that no workflows ran only when it receives `messages.ExecutionEventEnded` |
| R9                       | `workflow_progress.View` returns `tea.Quit` on Ctrl+C only after the command has ended, and keeps its error for `showProgress` to return. The lock is already held until Solo exits |
| R10                      | `workflow_progress.View` returns `tea.Interrupt` on Ctrl+C before the command has ended; `showProgress` then calls new `terminal.InterruptProcessGroup` |
| R11                      | Bubble Tea's alternate screen and terminal restore, as in `wflogs`; `Execute` in `root.go` prints the error after `Run` returns |
| R13                      | `clean.go` and `wflog.go` are not changed; live mode is off by default. The root entry is the only change to `wflogs` |
| C1                       | `execution_event_overview.Model` and its sub models are extended, not copied |
| C2                       | `domain.WorkflowStatus` and `domain.ContainerStatus` are not changed |
| C3                       | `domain.NewTimeline` already reports `WorkflowIncomplete` for a workflow that has not ended |
| C4                       | `confirm()` in the `PreRunE` of `destroy.go` and `rebuild.go` is not changed |
| C5                       | `CliContext.ProtectWithLock` is not changed, and the display closes inside it |
| C6                       | `Execute` in `root.go` is not changed |
| C7                       | `terminal.InterruptProcessGroup` signals the same processes as the terminal does today |

## Changes to existing code

| Package or file | Change | Needed by | Also used by |
|-----------------|--------|-----------|--------------|
| `cmd/solo/subcommand/{start,stop,restart,destroy,rebuild}.go` | Pass the `ProjectControl` method to `showProgress` instead of calling it | R1 | Nothing |
| `host/app/bubbletea/models/execution_event_overview` | Add `WithLiveUpdates()`, which passes the option to both sub models | R6 | `wflogs`, which does not set the option |
| `host/app/bubbletea/models/container_list` | Show the root entry, `Containers`, first; select it on entering a command instead of the first container; let the user move to it and back. Add `WithLiveUpdates()`, which builds the list from the entries received, ignores escape and keeps the selected container by `FullName` | R3, R5, R6, R7 | `wflogs`, which gains the root entry as the owner accepted. The rest is behind the option. Existing tests that expect the first container to be selected are updated; no others change |
| `host/app/bubbletea/models/container_timeline` | Clear when it receives `ContainerDeselected`. Add `WithLiveUpdates()`. In live mode: build the selected container's timeline from the entries received, and its output from the output received; keep the selected workflow, focus and which workflows are expanded. Share the conversion of line endings between output from files and from messages | R5, R6, R7, R8 | `wflogs`, which uses `ContainerDeselected` for the root entry. The rest is behind the option. Existing tests must pass unmodified |
| `host/app/bubbletea/messages` | Add the four messages listed under New code | R5, R6, R8 | `wflogs`, where only `ContainerDeselected` is sent |
| `host/app/audit/state_directory_auditor.go` | Move the conversion of an event to a timeline entry to `wf.NewTimelineEntry` | R2, R6 | Every recorded command. The entries are the same, and existing tests check them |

How the live parts fit together:

- **Starting.** `showProgress` creates the program, then subscribes an `EventForwarder` with its `Send` method, then runs
  it. The view starts the command from `Init`, so no event can be missed. `WithLiveUpdates()` gives `container_list` the
  focus when it is created, as `execution_event_history.WithActive()` does for its model.
- **The start of the command.** `Init` uses `tea.Sequence` to first send a `RunStartedEntry` with the current time, and
  then run the command. `tea.Sequence` delivers the first message before it runs the second command, so the entry
  arrives before any event. `domain.NewTimeline` already measures from this entry. `CliContext.TriggerDateTime` is not
  suitable, because it is set before the confirmation prompt.
- **Timeline entries.** Each pane keeps the entries that it receives, and builds its content from them with
  `domain.NewTimeline`. Both panes receive the same messages in the same order, so they always agree.
- **Step output.** `container_timeline` keeps the output of every step, for all containers, so that it is complete when
  the user selects another container. The output files are not read. The text of each event is combined in the same order
  as the auditor does. Only messages for the selected container cause its timeline to be drawn again.
- **Selecting a container.** The existing `ContainerSelected` message names the container. In live mode,
  `container_timeline` uses the entries and output that it already has, so there is nothing to load.
- **Ending.** The command's events have all been sent before `ExecutionEventEnded`, because `ProjectControl.record`
  waits for every subscriber. `Send` does nothing once the program has stopped, so closing the display early cannot
  block the command's events.
- **The root entry.** Moving to it sends a new `ContainerDeselected` message, so `container_timeline` clears and shows its
  existing text, "Select a container to view its timeline". `ExecutionEventDeselected` cannot be used, because in
  `wflogs` it also returns the focus to the command history.
- **No containers.** If there are none when `ExecutionEventEnded` arrives, `container_timeline` shows its existing text,
  "No workflows ran for this command".

## New code

| New item | Needed by | Why existing code is not enough |
|----------|-----------|---------------------------------|
| Package `host/app/bubbletea/views/workflow_progress` with `View` | R1, R3, R8, R9, R10 | `workflow_log.View` always contains the history, and has no command to run |
| `showProgress` in `cmd/solo/subcommand/progress.go` | R1, R9, R10 | `wflog.go` has the same steps for one command. Without a shared function, all five would repeat them |
| `workflow_progress.EventForwarder` | R6 | Implements the existing `events.Subscriber`. The existing subscribers are the auditor, which writes files, and the workflow guard |
| `wf.NewTimelineEntry` | R2, R6 | The conversion is private to the auditor. Sharing it keeps live entries the same as the recorded ones that `wflogs` shows |
| Package `host/infra/terminal` with `InterruptProcessGroup` | R10 | Nothing in Solo sends signals |
| `messages.TimelineEntryReceived` | R6 | No existing message carries a live timeline entry |
| `messages.StepOutputReceived` | R6 | No existing message carries step output |
| `messages.ContainerDeselected` | R5 | `ExecutionEventDeselected` returns the focus to the command history in `wflogs`, and `ContainerSelected` without a container means that no workflows ran |
| `messages.ExecutionEventEnded` | R8 | No existing message says that a command has ended |

`View` takes the command and a clock as constructor arguments, and `EventForwarder` takes the function that sends
messages. Tests can therefore set the time, and need neither a terminal nor a running program.

## Interfaces / data changes

None. No interface, stored data, protocol or file format changes.

## Test strategy

Paths are below `internal/pkg/host`. "List", "timeline" and "view" are `model_test.go` in
`app/bubbletea/models/container_list` and `container_timeline`, and `view_test.go` in
`app/bubbletea/views/workflow_progress`. "Forwarder" is `event_forwarder_test.go` in that same
view package. View tests publish events to an `EventForwarder` that sends its messages to the view.

| Acceptance criterion | Type | Location, or manual check number |
|----------------------|------|----------------------------------|
| AC1  | unit   | View: `Init` runs the command |
| AC1  | manual | M1 |
| AC2  | manual | M2 |
| AC3  | manual | M2 |
| AC4  | unit   | View: publish the same events to the auditor and the display, then compare the panes with those of `execution_event_overview` without live updates, reading the recording at the same size |
| AC5  | unit   | List and timeline: each key in `DefaultKeyMap()` and the page keys, after a live update |
| AC6  | unit   | View: a second `tea.WindowSizeMsg` |
| AC7  | unit   | View: events of workflows from both phases |
| AC7  | unit   | View: the start of the command is sent once, with the time from the clock, before the command runs |
| AC7  | manual | M1 |
| AC8  | unit   | List |
| AC9  | unit   | View |
| AC10 | unit   | View: when a step's completion is published, its exit code and duration are in the next draw. No timer is involved |
| AC11 | unit   | List |
| AC12 | unit   | View |
| AC13 | unit   | View |
| AC14 | unit   | Forwarder: output is sent as it is published. Timeline: output of an unfinished step is shown when received, and output received before its container was selected is shown on selection |
| AC14 | manual | M3 |
| AC15 | unit   | List (container) and timeline (workflow and focus) |
| AC16 | unit   | View |
| AC17 | unit   | View |
| AC18 | unit   | View: ended with and without an error |
| AC19 | unit   | View: Ctrl+C after the command succeeded returns `tea.Quit`, and no error is kept |
| AC19 | manual | M5 |
| AC20 | unit   | View: Ctrl+C before the command ends returns `tea.Interrupt` |
| AC20 | manual | M4 |
| AC21 | manual | M5 |
| AC22 | unit   | View: the command's error is kept unchanged |
| AC22 | manual | M5 |
| AC23 | unit   | `app/audit/state_directory_auditor_test.go`: existing tests, unmodified |
| AC23 | manual | M6 |
| AC25 | manual | M2 |
| AC26 | unit   | Existing tests of `workflow_log`, `container_list`, `container_timeline` and `execution_event_overview`. Only those that check the selection on entering a command, or the lines of the list, are updated |
| AC27 | unit   | View: other recordings exist |
| AC28 | unit   | List, with and without live updates |
| AC29 | unit   | Timeline |
| AC30 | unit   | Timeline |
| AC33 | unit   | View: Ctrl+C after the command failed returns `tea.Quit`, and its error is kept |
| AC33 | manual | M5 |
| AC34 | manual | M5 |
| AC35 | unit   | `infra/terminal/terminal_test.go`: the test binary runs itself in its own process group with a child that is sleeping, and the child has exited when `InterruptProcessGroup` returns |
| AC35 | manual | M4 |
| AC36 | unit   | List, and `app/bubbletea/views/workflow_log/view_test.go`, which also checks that moving to the root entry keeps the focus in the container list |

### Manual checks

All use a project whose service has pre-execute, pre-stop and pre-destroy steps. One pre-execute step prints a line
every 2 seconds for 10 seconds.

- M1 (AC1, AC7)
    - Why manual: needs Docker and a real terminal.
    - Steps: Run `solo start`, `solo restart`, `solo rebuild`, `solo stop` and `solo destroy`, closing each display with
      Ctrl+C once `docker ps` in a second terminal shows that the command has finished.
    - Expected: The display opens each time. After `restart` and `rebuild`, one timeline per container has the workflows
      from before and after, with increasing times.
- M2 (AC2, AC3, AC25)
    - Why manual: the prompt reads the real standard input, and commands have no test harness.
    - Steps: Run `solo destroy` and `solo rebuild` without `--yes`, answering `n` and then `y`. Run `solo clean`,
      answering `y`.
    - Expected: `n` ends the command without the display, and the containers are still running. `y` opens the display.
      `clean` never opens it.
- M3 (AC14)
    - Why manual: the timing depends on output from a real container.
    - Steps: Run `solo start`, select the container and watch the step that prints lines.
    - Expected: Each line appears about 2 seconds after the last, before the step finishes.
- M4 (AC20, AC35)
    - Why manual: needs a real Docker Compose process and a terminal in raw mode.
    - Steps: Press Ctrl+C while `solo start` is pulling or creating containers, then run `echo $?` and
      `pgrep -af 'docker.*compose'`. Repeat while it waits for a workflow.
    - Expected: The display closes, the exit code is not 0 and Solo's Compose process is not listed. A new `solo start`
      can lock the project.
- M5 (AC19, AC21, AC22, AC33, AC34)
    - Why manual: needs a real terminal, and a second one.
    - Steps: Close the display after a success, after a failing pre-execute step and after an interrupt, typing at the
      shell and running `echo $?` each time. While the display of a finished command is open, run `solo stop` in a second terminal.
    - Expected: Earlier content and the cursor are visible, and typing is echoed. The exit code is 0 after the success
      and 1 after the others. The failure's error is the same as from
      the previous release of Solo. `solo stop` reports that it could not acquire the lock.
- M6 (AC23)
    - Why manual: needs Docker.
    - Steps: Run `solo start` on a new project with the previous release of Solo, then `solo destroy`, then `solo start`
      with this version. Compare the two `start` recordings in `wflogs`.
    - Expected: Both have the same workflows, steps, exit codes and statuses.

## Documentation to update

- `.claude/rules/cli-commands.md`: "Commands stay thin: parse flags, build the control object through its `app.*Factory`,
  call one method." Lifecycle commands now pass that method to the progress display.

## Risks

- **Compose warnings.** `start` and `rebuild` reload the project while the display is open, and the compose library can
  print warnings to standard error, such as for an unset variable. These can garble part of the display until it is
  redrawn. Accepted by the owner.
- **`wflogs` regressions.** The panes are shared. The root entry changes `wflogs` on purpose, and some of its tests with
  it, so those changes need care in review. The other live behaviour is behind an option.
- **Interrupting.** While waiting for its child processes, Solo can collect the exit status that the interrupted command
  expected. The command is ending anyway, but the error recorded for it in the history can then be misleading. If Docker
  Compose ignores the interrupt, Solo waits, and a second Ctrl+C ends Solo at once.
- **New message.** After an interrupt, Solo prints `Error: interrupted`. Today it prints nothing.
- **Different paths to the same result.** `wflogs` builds its content from files, and the display from events. The test
  for AC4 compares the two. If two events of one container are published at the same moment, the auditor and the display
  can receive them in a different order.
- **Start time.** The display and the auditor each take the time as the command starts, a few milliseconds apart. Times
  are shown to 0.1 seconds, so one can occasionally differ by 0.1 seconds from `wflogs`.
- **Slowing the command.** `program.Send()` waits until the display accepts the message. If drawing is slow, the
  subscriber's buffer of 30 events can fill, and publishing then waits. The auditor has the same effect today, because
  it writes each event to disk.
- **Memory.** All step output of the command is kept in memory until Solo exits. `wflogs` holds that of one container.
- **Ended commands look the same as running ones.** Nothing in the display says that the command has ended, so a user can
  interrupt a command that they thought was finished. Accepted by the owner.
- **Large output.** The selected container's output is drawn again for each message. Many megabytes from one step could
  make updates slower than the 250 ms in R6.
- **`showProgress` has no unit tests.** It needs a real terminal, and `make test` does not run tests in `cmd`. It is kept
  to starting the display and returning the result, and is covered by M1, M4 and M5.
- **Without a terminal.** Non-interactive use is out of scope, so nothing detects it, but lifecycle commands work there
  today and would stop working. Without any terminal, as in most CI jobs, the display cannot open and the command fails
  without starting. With only the output redirected, the display is drawn into the output and waits for Ctrl+C.
- **Platforms.** Signalling a process group does not compile on Windows. The README covers only macOS and Linux.

## Alternatives considered

- **Reading the files repeatedly, with or without live events for the selected container:** rejected by the owner, who
  does not want polling.
- **Ignoring the events of containers that are not selected:** needs less memory, but the list could then change only by
  reading the file again. Output would also have to be combined from files and events, which could lose or repeat some.
- **Reading the start time from `events.jsonl`:** exactly the time that `wflogs` uses, but it needs the file's location
  and a read during the command, to avoid a difference of a few milliseconds.
- **Sending the start of the command as an event:** also exact, but every subscriber would receive a new kind of event.
- **Keeping the entries in one pane and passing them to the other:** Bubble Tea does not deliver the results of commands
  in a fixed order, so an older timeline could replace a newer one.
- **A separate copy of the panes for live use:** would leave `wflogs` untouched, but breaks C1.
- **Adding the live behaviour to `workflow_log.View`:** it would need options to remove the history and run a command,
  which makes both displays harder to follow.
- **Running Docker Compose with a cancellable context:** would stop only Compose, not other child processes, and needs a
  context passed through the orchestrator and its factory. Signalling the process group matches today's behaviour.
