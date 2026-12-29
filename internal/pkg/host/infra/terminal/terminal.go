package terminal

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// InterruptProcessGroup interrupts Solo's child processes, and waits for them to exit. It
// signals the whole process group, as the terminal does for Ctrl+C outside of raw mode.
func InterruptProcessGroup() error {
	// Solo is in the group too, and must outlive the signal to wait for its children
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, syscall.SIGINT)

	if err := syscall.Kill(0, syscall.SIGINT); err != nil {
		signal.Stop(interrupted)

		return fmt.Errorf("failed to signal process group: %w", err)
	}

	// From here, another interrupt ends Solo without waiting any longer
	<-interrupted
	signal.Stop(interrupted)

	return waitForChildren()
}

func waitForChildren() error {
	for {
		_, err := syscall.Wait4(-1, nil, 0, nil)

		switch {
		case errors.Is(err, syscall.ECHILD):
			// No children are left
			return nil
		case err != nil && !errors.Is(err, syscall.EINTR):
			return fmt.Errorf("failed to wait for child processes: %w", err)
		}
	}
}
