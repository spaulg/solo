package terminal

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
)

// interruptGracePeriod is how long to wait for an interrupt to end the process.
const interruptGracePeriod = 1 * time.Second

// IsInteractive reports whether both the input and output are a terminal.
func IsInteractive(input *os.File, output *os.File) bool {
	return term.IsTerminal(input.Fd()) && term.IsTerminal(output.Fd())
}

// InterruptProcessGroup interrupts this process and its child processes, as
// pressing Ctrl+C does when the terminal is not in raw mode. It returns only if
// the interrupt does not end this process.
func InterruptProcessGroup() error {
	if err := syscall.Kill(0, syscall.SIGINT); err != nil {
		return fmt.Errorf("failed to interrupt process group: %w", err)
	}

	time.Sleep(interruptGracePeriod)

	return nil
}
