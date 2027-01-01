package container_timeline

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/domain"
)

const stepIndent = 4
const outputIndent = 6

func (t Model) renderMessage(message string) tea.View {
	return tea.NewView(
		lipgloss.NewStyle().
			Width(t.width).
			MaxWidth(t.width).
			Height(t.height).
			MaxHeight(t.height).
			Align(lipgloss.Center, lipgloss.Center).
			Foreground(lipgloss.Color("241")).
			Render(message),
	)
}

func (t Model) renderHeader() string {
	hint := "enter to view"
	if t.activeModel.IsActive(t.modelID) {
		hint = "enter to expand or collapse · esc to return"

		if t.isOrchestratorSelected() {
			hint = "esc to return"
		}
	}

	return lipgloss.NewStyle().MaxWidth(t.width).Render(
		t.styles.Title.Render(t.containerName) + "  " + t.styles.Muted.Render(hint),
	)
}

// wrap splits content into lines that fit the pane, all indented by the same amount.
func (t Model) wrap(content string, indent int) []string {
	return strings.Split(lipgloss.NewStyle().PaddingLeft(indent).Width(t.width).Render(content), "\n")
}

// workflowNameWidth returns the width of the longest name, to line up the headings.
func (t Model) workflowNameWidth() int {
	width := 0
	for _, workflow := range t.workflows {
		width = max(width, lipgloss.Width(workflow.name()))
	}

	return width
}

// name returns the name to show for a workflow or an action, which has the form
// "Creating network default".
func (t workflowView) name() string {
	if t.action == nil {
		return t.timeline.Name
	}

	return strings.TrimSpace(
		t.action.Action + " " + strings.ToLower(t.action.ResourceType) + " " + t.action.Resource,
	)
}

func (t workflowView) offset() time.Duration {
	if t.action == nil {
		return t.timeline.Offset
	}

	return t.action.Offset
}

func (t Model) renderHeading(view workflowView, selected bool, nameWidth int) string {
	name := view.name()
	padding := strings.Repeat(" ", nameWidth-lipgloss.Width(name))
	if selected {
		name = t.styles.Selected.Render(name)
	}

	if view.action != nil {
		return fmt.Sprintf(
			"  %s %s  %s",
			t.renderActionStatus(view.action.Status),
			name+padding,
			t.styles.Muted.Render(fmt.Sprintf("%s · %s", view.action.Status, formatOffset(view.action.Offset))),
		)
	}

	workflow := view.timeline

	steps := fmt.Sprintf("%d steps", len(workflow.Steps))
	if len(workflow.Steps) == 1 {
		steps = "1 step"
	}

	marker := "▸"
	if view.expanded {
		marker = "▾"
	}

	return fmt.Sprintf(
		"%s %s %s  %s",
		marker,
		t.renderStatus(workflow.Status),
		name+padding,
		t.styles.Muted.Render(fmt.Sprintf("%s · %s · %s", workflow.Status, steps, formatOffset(workflow.Offset))),
	)
}

// renderStatus uses a different symbol for each status. The heading also has the
// status in words.
func (t Model) renderStatus(status domain.WorkflowStatus) string {
	switch status {
	case domain.WorkflowSucceeded:
		return t.styles.Succeeded.Render("✓")
	case domain.WorkflowFailed:
		return t.styles.Failed.Render("✗")
	case domain.WorkflowTimedOut:
		return t.styles.Failed.Render("!")
	case domain.WorkflowSkipped:
		return t.styles.Muted.Render("–")
	default:
		return t.styles.Incomplete.Render("…")
	}
}

func (t Model) renderActionStatus(status domain.ActionStatus) string {
	switch status {
	case domain.ActionDone:
		return t.styles.Succeeded.Render("✓")
	case domain.ActionFailed:
		return t.styles.Failed.Render("✗")
	default:
		return t.styles.Incomplete.Render("…")
	}
}

func (t Model) renderSteps(steps []domain.StepTimeline) []string {
	if len(steps) == 0 {
		return t.wrap(t.styles.Muted.Render("(no steps ran)"), stepIndent)
	}

	var lines []string
	for _, step := range steps {
		lines = append(lines, t.renderStep(step)...)
		lines = append(lines, t.renderOutput(t.outputs[step.ID])...)
	}

	return lines
}

// renderStep renders the name of a step, if it has one, and its command. The first line
// has the time at which the step started.
func (t Model) renderStep(step domain.StepTimeline) []string {
	command := t.renderCommand(step)
	details := "  " + t.styles.Muted.Render("("+describeStep(step)+")")
	offset := "  " + t.styles.Muted.Render(formatOffset(step.Offset))

	if step.Name == "" {
		return t.wrap(command+offset+details, stepIndent)
	}

	return append(
		t.wrap(t.styles.StepName.Render(step.Name)+offset, stepIndent),
		t.wrap(command+details, stepIndent)...,
	)
}

func (t Model) renderCommand(step domain.StepTimeline) string {
	parts := make([]string, 0, len(step.Arguments)+1)
	parts = append(parts, quoteArgument(step.Command))

	for _, argument := range step.Arguments {
		parts = append(parts, quoteArgument(argument))
	}

	style := t.styles.Command
	if step.Finished && step.ExitCode != 0 {
		style = t.styles.Failed
	}

	return style.Render("$ " + strings.Join(parts, " "))
}

func (t Model) renderOutput(output stepOutput) []string {
	if output.err != nil {
		return t.wrap(t.styles.Error.Render("Failed to read output: "+output.err.Error()), outputIndent)
	}

	if strings.TrimSpace(output.content) == "" {
		return t.wrap(t.styles.Muted.Render("(no output)"), outputIndent)
	}

	return t.wrap(output.content, outputIndent)
}

func describeStep(step domain.StepTimeline) string {
	var details []string

	if step.WorkingDirectory != "" {
		details = append(details, "path: "+step.WorkingDirectory)
	}

	if step.Finished {
		details = append(details, fmt.Sprintf("exit: %d", step.ExitCode), "took "+formatDuration(step.Duration))
	} else {
		details = append(details, "not finished")
	}

	return strings.Join(details, ", ")
}

func formatOffset(offset time.Duration) string {
	return "+" + formatDuration(offset)
}

// formatDuration has the form 12.3s or, from one minute, 1m12.3s.
func formatDuration(duration time.Duration) string {
	// Round first, so that 59.96s becomes 1m0.0s and not 60.0s
	duration = max(0, duration.Round(100*time.Millisecond))

	minutes := duration / time.Minute
	seconds := (duration % time.Minute).Seconds()

	if minutes > 0 {
		return fmt.Sprintf("%dm%.1fs", minutes, seconds)
	}

	return fmt.Sprintf("%.1fs", seconds)
}

func quoteArgument(argument string) string {
	if argument == "" || strings.ContainsAny(argument, " \t\n\"'\\$`") {
		return strconv.Quote(argument)
	}

	return argument
}
