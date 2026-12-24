# Tasks: Workflow progress display

Spec: ./spec.md · Plan: ./plan.md

Go tests cannot compile against code that does not exist, so new code starts with a skeleton task (types and signatures, no behaviour). A "failing tests" task is done when its tests compile and fail for the expected reason; `make test` is expected to fail until the task that follows it. Every other task leaves `make lint` and `make test` passing.

The plan's prerequisite, streaming step output from the entrypoint, is already committed (`de8c647`). Scrolling in `workflow_event_tree`, which the display and `wflogs` share, is also done, with tests.

## Lifecycle events

- [x] T1 (AC27, AC28, AC29): Write tests for the existing `stopGuard` and `destroyGuard`: success, workflow failure (logs a warning, returns no error) and launch failure (returns an error, never waits). These should pass immediately.
- [x] T2 (AC14): Add `ContainersAwaitedEvent` and `TimeoutEvent` to `wms/wf`. Pass `events.Manager` to `WorkflowGuard` and its factory, and update the wiring and existing tests. No behaviour change.
- [x] T3 (AC14, AC29): Write failing tests that the guard publishes `TimeoutEvent` when it stops waiting, and does not when the workflow completes or fails.
- [x] T4 (AC14, AC29): Publish `TimeoutEvent` from the guard.
- [x] T5 (AC8, AC24): Write failing tests that `ProjectControl` publishes `ContainersAwaitedEvent` with the right containers for start, stop and destroy, once for each half of restart and rebuild, and not at all when there is nothing to wait for.
- [x] T6 (AC8, AC20, AC24): Publish `ContainersAwaitedEvent`, and add the new expectation to the existing `ProjectControl` tests without changing their other assertions.

## Cleanup permission

- [x] T7 (AC16): Add the `awaitCleanup` parameter to `ProjectControl.Clean`, not yet called. `clean.go` passes a function that returns at once, so behaviour is unchanged.
- [x] T8 (AC16, AC30, AC31, AC32, AC33): Write failing tests for `Clean`: nothing is deleted before `awaitCleanup` returns, the state directory is deleted afterwards, and `awaitCleanup` is not called if destroying fails.
- [x] T9 (AC16, AC30, AC31, AC32, AC33): Call `awaitCleanup` between destroy and cleanup.

## Supporting pieces

- [x] T10 (AC20): Add `CliContext.ExecutionName` and use it in the auditor. The directory name is unchanged.
- [x] T11 (AC20): Write a test that `ExecutionName` returns the existing directory name format.
- [x] T12 (AC18): Add `CliContext.Unlock`.
- [x] T13 (AC18): Write tests that a second lock fails while the first is held, succeeds after `Unlock`, and that `Unlock` without a lock is harmless.
- [x] T14 (AC12, AC26): Add `infra/terminal` with terminal detection and the process group interrupt. Make `charmbracelet/x/term` a direct dependency at its current version.
- [x] T15 (AC26): Write tests that detection returns false when either input or output is a file or pipe.
- [x] T16 (AC1, AC8): Add a message to `components/heading` that changes its text.
- [x] T17 (AC1, AC8): Write a test for the heading text change.

## Existing panes: protect `wflogs`

- [x] T18 (AC9, AC20): Write tests for the current behaviour of `workflow_event_tree`: loading, order, first-row selection, movement keys, Enter, Esc, and a golden view. Scrolling is already covered. These should pass immediately. A later task may change them only for a deliberate change to `wflogs`, and must say why.
- [x] T19 (AC9, AC20): Write tests for the current behaviour of `execution_event_overview`: resizing, and focus moving between the tree and output. Add any gaps in the `workflow_event_output` tests: opens at the top, and scroll keys. Same rule as T18.
- [x] T20 (AC10, AC20): Hold the selection in `workflow_event_tree` by workflow and container name instead of by index. No behaviour change.

## Existing panes: live tree

- [x] T21 (AC2): Add the new messages, and the live options on `workflow_event_tree` passed through `execution_event_overview`, not yet acted on.
- [x] T22 (AC2, AC4, AC5): Write failing tests for live content: entries added and updated by messages, replicas listed separately, workflows in `wms.WorkflowNames` order however they arrive, waiting containers, and each state readable with styles stripped.
- [x] T23 (AC2, AC4, AC5): Implement live entries, states and the waiting group.
- [x] T24 (AC9, AC10, AC11, AC22): Write failing tests for live navigation: first entry pre-selected, selection kept when entries are added above or below, Esc doing nothing, and scrolling still keeping the selection visible with waiting containers and states shown.
- [x] T25 (AC9, AC10, AC11, AC22): Implement live selection, and extend the existing scrolling to the new rows.

## Existing panes: live output

- [x] T26 (AC6): Add the live options on `workflow_event_output`, passed through `execution_event_overview`, not yet acted on.
- [x] T27 (AC6, AC7): Write failing tests for live content: steps shown in order from messages, a running step gaining its exit code, output appended as messages arrive (including a line or line ending split between two), output for other entries ignored, and no file read for an entry with no earlier output. When the selection changes: previous output discarded, recorded output read once per change (including on returning to an earlier entry), then joined to messages without repeats or gaps when the file is ahead of, behind and level with the display; and files deleted by another command.
- [x] T28 (AC6, AC7): Implement steps and output from messages, and the read of recorded output when the selection changes.
- [x] T29 (AC10, AC11): Write failing tests for following: end kept in view, position kept after the user scrolls, and following resumed for a new selection.
- [x] T30 (AC10, AC11): Implement follow mode.

## Progress view

- [x] T31 (AC1): Add a `views/workflow_progress` skeleton that places the existing heading above the existing overview, with its run states (working, awaiting cleanup, cleaning and finished), event queue and progress state.
- [x] T32 (AC2, AC3, AC4, AC6, AC13, AC14, AC27, AC28, AC29): Write failing tests for the progress state: skipped and empty workflows produce no entry, waiting containers, failed step and exit code, timeout, error event, failure not overwritten by a late completion, stop or destroy failures marked as warnings, and step output given the correct position.
- [x] T33 (AC2, AC3, AC4, AC6, AC13, AC14, AC27, AC28, AC29): Implement the progress state and the messages it produces for the panes.
- [x] T34 (AC6, AC17, AC18, AC21): Write failing tests for the commands `Init` returns: the work runs once, events arrive in order with the result last, the lock is released after the work returns and before the result arrives, and the work's error is kept unchanged. Once the view stops accepting events, publishing does not block and cleanup is permitted.
- [x] T35 (AC6, AC17, AC18, AC21): Implement `Init`: the command that runs the work, and the command that waits for the next event.
- [x] T36 (AC1, AC8, AC13, AC22, AC24): Write failing tests for the working state: nothing rendered and no full screen until containers are awaited, quits if the work finishes first, layout, command in the heading, pre-stop and pre-destroy workflows still selectable once the start workflows are listed, one container failing while another updates, and resizing.
- [x] T37 (AC1, AC8, AC13, AC22, AC24): Implement the working state.
- [x] T38 (AC12, AC15, AC17, AC27, AC28, AC29): Write failing tests for finishing: result and closing hint shown for success, success with warnings and failure; still navigable; and Ctrl+C interrupts while working but only closes once finished.
- [x] T39 (AC12, AC15, AC17, AC27, AC28, AC29): Implement the finished state and Ctrl+C handling.
- [x] T40 (AC16, AC30, AC31, AC32, AC34): Write failing tests for cleanup: navigable while paused, `c` permits cleanup, `c` does nothing in other states, Ctrl+C while paused interrupts without permitting it, permitted at once with `--yes` or when nothing has been displayed, output hidden while cleaning, the view closes itself when cleanup ends, and it stays open if destroying fails.
- [x] T41 (AC16, AC30, AC31, AC32, AC34): Implement the cleanup states.
- [x] T42 (AC19, AC27, AC28, AC29): Write failing golden tests for the closing summary: success, failure with step and exit code, timeout, warnings, and containers with no steps.
- [x] T43 (AC19, AC27, AC28, AC29): Implement the summary from the progress state.

## Wiring

- [x] T44 (AC25, AC26): Add a `showProgress` skeleton in `cmd/solo/subcommand`, with the terminal check, interrupt, output writer and program options injected.
- [x] T45 (AC12, AC17, AC19, AC25, AC26, AC31, AC33): Write failing tests for `showProgress`: without a terminal it runs the work, writes nothing and never pauses for cleanup; the summary is printed after the display closes; the work's error is returned unchanged; Ctrl+C or any other exit before the work finishes prints the summary, then interrupts; and the work still runs exactly once and finishes if the display cannot start or fails while open.
- [x] T46 (AC12, AC17, AC19, AC25, AC26, AC31, AC33): Implement `showProgress`.
- [x] T47 (AC1, AC25): Use `showProgress` in `start`, `stop` and `restart`.
- [x] T48 (AC1, AC23, AC25): Use `showProgress` in `destroy` and `rebuild`.
- [x] T49 (AC16, AC23, AC33, AC34): Use `showProgress` in `clean`, passing on `--yes` and `awaitCleanup`, and remove the temporary function from T7.
- [x] T50 (AC8): Hold `logrus` output in `infra/terminal` while the display is open, and write it to stderr after it closes. This is the one agreed exception to the rule against new `logrus` uses (see plan, Risks); do not use it anywhere else.
- [x] T51 (AC8): Write tests that held output is not written while the display is open, is written in order afterwards, and that the original output is restored.

## Verification

- [ ] T52 (AC6, AC12, AC19, AC20, AC23, AC25, AC31): Check by hand with Docker, using a throwaway project because `destroy` and `clean` delete data. Cover live output; terminal state after success, failure and Ctrl+C; no leftover `docker compose` process after Ctrl+C; `wflogs` content; confirmation prompts accepted and declined; redirected output; and Ctrl+C while `clean` is paused. Record the results here.
- [ ] T53: `make lint` and `make test` pass
