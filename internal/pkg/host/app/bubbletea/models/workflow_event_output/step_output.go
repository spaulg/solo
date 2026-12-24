package workflow_event_output

import (
	"strings"
	"unicode"
)

const outputIndent = "   "

// stepOutput holds the output of one step, tidied for display as it is appended.
// It is tidied in the same way as recorded output: line endings are normalised,
// empty lines are dropped, and space around the whole output is trimmed.
type stepOutput struct {
	lines []string
	// partial is the last line, which has not ended yet
	partial []byte
	// next is the position within the recorded output of whatever is still to come
	next int64
}

// appendAt appends output that starts at the given position. Any part that has
// already been appended is skipped.
func (t *stepOutput) appendAt(offset int64, output string) {
	end := offset + int64(len(output))
	if end <= t.next {
		return
	}

	if offset < t.next {
		output = output[t.next-offset:]
	}

	t.next = end

	output = strings.ReplaceAll(output, "\r\n", "\n")
	output = strings.ReplaceAll(output, "\r", "\n")

	for i, part := range strings.Split(output, "\n") {
		if i > 0 {
			t.endLine()
		}

		if len(t.lines) == 0 && len(t.partial) == 0 {
			part = strings.TrimLeftFunc(part, unicode.IsSpace)
		}

		t.partial = append(t.partial, part...)
	}
}

func (t *stepOutput) endLine() {
	if len(t.partial) > 0 {
		t.lines = append(t.lines, outputIndent+string(t.partial))
	}

	t.partial = t.partial[:0]
}

// appendLinesTo adds the output to the given lines.
func (t *stepOutput) appendLinesTo(lines []string) []string {
	start := len(lines)
	lines = append(lines, t.lines...)

	if len(t.partial) > 0 {
		lines = append(lines, outputIndent+string(t.partial))
	}

	for len(lines) > start && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	if len(lines) > start {
		lines[len(lines)-1] = strings.TrimRightFunc(lines[len(lines)-1], unicode.IsSpace)
	}

	return lines
}
