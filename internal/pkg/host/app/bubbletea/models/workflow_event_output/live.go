package workflow_event_output

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

// Recorded output is written separately from the messages reporting it, so may
// be slightly behind them.
const recordedOutputWait = 1 * time.Second
const recordedOutputRetryInterval = 50 * time.Millisecond

// liveOutput is the state used to show a run while it is still in progress. Only
// the selected entry's output is held.
type liveOutput struct {
	steps map[liveEntry][]*liveStep

	// readID identifies the latest read of recorded output
	readID int
	// held is output that arrived during that read
	held []messages.WorkflowStepOutput

	// following keeps the end of the output in view
	following bool
}

type liveEntry struct {
	workflowName  string
	containerName string
}

type liveStep struct {
	id      string
	meta    domain.WorkflowStepLogMeta
	running bool

	// size is the length of the output reported so far, in bytes
	size int64

	output      stepOutput
	unavailable bool
}

// recordedOutputLoaded carries the recorded output of the selected entry. Steps
// whose output does not exist are left out.
type recordedOutputLoaded struct {
	readID  int
	outputs map[string]string
	err     error
}

type recordedOutputRequest struct {
	stepID   string
	filePath string
	size     int64
}

// WithLive shows steps and output as they are reported by messages, instead of
// only what has been recorded.
func WithLive() Option {
	return func(model *Model) {
		model.live = &liveOutput{
			steps:     make(map[liveEntry][]*liveStep),
			following: true,
		}
	}
}

func (t *Model) updateLive(msg tea.Msg) {
	switch m := msg.(type) {
	case messages.WorkflowStepUpdated:
		t.updateLiveStep(m)

	case messages.WorkflowStepOutput:
		t.appendLiveOutput(m)

	case recordedOutputLoaded:
		t.joinRecordedOutput(m)
	}
}

func (t *Model) updateLiveStep(msg messages.WorkflowStepUpdated) {
	entry := liveEntry{workflowName: msg.WorkflowName, containerName: msg.ContainerName}

	step := t.findLiveStep(entry, msg.StepID)
	if step == nil {
		step = &liveStep{id: msg.StepID}
		t.live.steps[entry] = append(t.live.steps[entry], step)
	}

	step.running = msg.ExitCode == nil
	step.meta.Command = msg.Command
	step.meta.Arguments = msg.Arguments
	step.meta.WorkingDirectory = msg.WorkingDirectory

	if msg.ExitCode != nil {
		step.meta.ExitCode = *msg.ExitCode
	}

	if t.isSelected(entry) {
		t.showLiveOutput()
	}
}

func (t *Model) appendLiveOutput(msg messages.WorkflowStepOutput) {
	entry := liveEntry{workflowName: msg.WorkflowName, containerName: msg.ContainerName}

	step := t.findLiveStep(entry, msg.StepID)
	if step == nil {
		return
	}

	step.size = msg.Offset + int64(len(msg.Output))

	switch {
	case !t.isSelected(entry):
		// Recorded, so it can be read if the entry is selected

	case t.loading:
		t.live.held = append(t.live.held, msg)

	default:
		step.output.appendAt(msg.Offset, msg.Output)
		t.showLiveOutput()
	}
}

// selectLive discards the previous selection's output, and reads what has been
// recorded for the new one.
func (t *Model) selectLive(sel selection) tea.Cmd {
	t.discardLiveOutput()

	t.selection = &sel
	t.err = nil
	t.live.readID++
	t.live.following = true

	workflowPath := filepath.Join(t.auditLogsPath, sel.executionEventName, sel.workflowName)

	var requests []recordedOutputRequest
	for _, step := range t.live.steps[sel.liveEntry()] {
		if step.size > 0 {
			requests = append(requests, recordedOutputRequest{
				stepID:   step.id,
				filePath: filepath.Join(workflowPath, step.id+combinedOutputFileSuffix),
				size:     step.size,
			})
		}
	}

	t.loading = len(requests) > 0
	if !t.loading {
		t.showLiveOutput()

		return nil
	}

	return t.readRecordedOutput(t.live.readID, requests)
}

func (t *Model) discardLiveOutput() {
	t.live.held = nil

	if t.selection == nil {
		return
	}

	for _, step := range t.live.steps[t.selection.liveEntry()] {
		step.output = stepOutput{}
		step.unavailable = false
	}
}

func (t Model) readRecordedOutput(readID int, requests []recordedOutputRequest) tea.Cmd {
	return func() tea.Msg {
		loaded := recordedOutputLoaded{readID: readID, outputs: make(map[string]string)}
		deadline := time.Now().Add(recordedOutputWait)

		for _, request := range requests {
			output, err := t.readRecordedStep(request, deadline)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}

			if err != nil {
				loaded.err = fmt.Errorf("failed to read step %s output: %w", request.stepID, err)
				break
			}

			loaded.outputs[request.stepID] = output
		}

		return loaded
	}
}

// readRecordedStep reads a step's output, waiting until the deadline for all that
// has been reported to be recorded.
func (t Model) readRecordedStep(request recordedOutputRequest, deadline time.Time) (string, error) {
	for {
		output, err := t.readFile(request.filePath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		complete := err == nil && int64(len(output)) >= request.size
		if complete || time.Now().After(deadline) {
			return output, err
		}

		time.Sleep(recordedOutputRetryInterval)
	}
}

func (t Model) readFile(filePath string) (string, error) {
	reader, err := t.logReader.NewReader(filePath)
	if err != nil {
		return "", err
	}

	defer func() {
		_ = reader.Close()
	}()

	data, err := io.ReadAll(reader)

	return string(data), err
}

// joinRecordedOutput shows recorded output, followed by what arrived during the read.
func (t *Model) joinRecordedOutput(msg recordedOutputLoaded) {
	if !t.loading || msg.readID != t.live.readID {
		return
	}

	t.loading = false
	t.err = msg.err

	for _, step := range t.live.steps[t.selection.liveEntry()] {
		if step.size == 0 {
			continue
		}

		output, ok := msg.outputs[step.id]
		step.unavailable = !ok
		step.output.appendAt(0, output)
	}

	held := t.live.held
	t.live.held = nil

	for _, output := range held {
		step := t.findLiveStep(t.selection.liveEntry(), output.StepID)
		step.output.appendAt(output.Offset, output.Output)
	}

	t.showLiveOutput()
}

func (t *Model) showLiveOutput() {
	if t.loading {
		return
	}

	t.viewport.SetContentLines(t.renderLiveOutput())
	t.followEnd()
}

func (t *Model) followEnd() {
	if t.live != nil && t.live.following {
		t.viewport.GotoBottom()
	}
}

func (t Model) renderLiveOutput() []string {
	steps := t.live.steps[t.selection.liveEntry()]
	if len(steps) == 0 {
		return []string{t.styles.Muted.Render("No steps were executed for this container")}
	}

	var lines []string

	for i, step := range steps {
		if i > 0 {
			lines = append(lines, "")
		}

		result := fmt.Sprintf("exit: %d", step.meta.ExitCode)
		if step.running {
			result = "running"
		}

		lines = append(lines, t.renderCommand(&step.meta, result), "")

		if step.unavailable {
			lines = append(lines, t.styles.Muted.Render(outputIndent+"(recorded output is no longer available)"))
		}

		withoutOutput := len(lines)
		lines = step.output.appendLinesTo(lines)

		if len(lines) == withoutOutput && !step.unavailable && !step.running {
			lines = append(lines, t.styles.Muted.Render(outputIndent+"(no output)"))
		}
	}

	return lines
}

func (t Model) findLiveStep(entry liveEntry, stepID string) *liveStep {
	steps := t.live.steps[entry]

	index := slices.IndexFunc(steps, func(step *liveStep) bool {
		return step.id == stepID
	})

	if index < 0 {
		return nil
	}

	return steps[index]
}

func (t Model) isSelected(entry liveEntry) bool {
	return t.selection != nil && t.selection.liveEntry() == entry
}

func (t selection) liveEntry() liveEntry {
	return liveEntry{workflowName: t.workflowName, containerName: t.containerName}
}
