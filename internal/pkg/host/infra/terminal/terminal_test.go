package terminal

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/suite"
)

const helperVariable = "SOLO_TEST_INTERRUPT_PROCESS_GROUP"

func TestTerminalTestSuite(t *testing.T) {
	// The test runs itself, because the signal reaches the whole process group
	if os.Getenv(helperVariable) != "" {
		if err := interruptSleepingChild(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		os.Exit(0)
	}

	suite.Run(t, new(TerminalTestSuite))
}

type TerminalTestSuite struct {
	suite.Suite
}

// interruptSleepingChild returns an error if the child is running after the interrupt.
func interruptSleepingChild() error {
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		return fmt.Errorf("failed to start child: %w", err)
	}

	if err := InterruptProcessGroup(); err != nil {
		return fmt.Errorf("failed to interrupt: %w", err)
	}

	if err := syscall.Kill(child.Process.Pid, 0); !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("child is still running: %v", err)
	}

	return nil
}

func (t *TerminalTestSuite) TestInterruptProcessGroup_WaitsForChildren() {
	// nolint:gosec
	helper := exec.Command(os.Args[0], "-test.run=^TestTerminalTestSuite$")
	helper.Env = append(os.Environ(), helperVariable+"=1")
	helper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	output, err := helper.CombinedOutput()

	// Leave nothing running if the child was not interrupted
	_ = syscall.Kill(-helper.Process.Pid, syscall.SIGKILL)

	t.NoError(err, string(output))
}
