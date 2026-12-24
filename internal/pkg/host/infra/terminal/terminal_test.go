package terminal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/x/term"
	"github.com/stretchr/testify/suite"
)

func TestTerminalTestSuite(t *testing.T) {
	suite.Run(t, new(TerminalTestSuite))
}

type TerminalTestSuite struct {
	suite.Suite

	terminal *os.File
}

func (t *TerminalTestSuite) SetupTest() {
	// Opening a pseudo terminal's controlling side does not need a real terminal
	terminal, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil || !term.IsTerminal(terminal.Fd()) {
		t.T().Skip("no pseudo terminal available")
	}

	t.terminal = terminal
}

func (t *TerminalTestSuite) TearDownTest() {
	if t.terminal != nil {
		_ = t.terminal.Close()
	}
}

func (t *TerminalTestSuite) TestIsInteractive_Terminal() {
	t.True(IsInteractive(t.terminal, t.terminal))
}

func (t *TerminalTestSuite) TestIsInteractive_File() {
	file, err := os.Create(filepath.Join(t.T().TempDir(), "output"))
	t.Require().NoError(err)
	defer file.Close()

	t.False(IsInteractive(t.terminal, file))
	t.False(IsInteractive(file, t.terminal))
}

func (t *TerminalTestSuite) TestIsInteractive_Pipe() {
	reader, writer, err := os.Pipe()
	t.Require().NoError(err)
	defer reader.Close()
	defer writer.Close()

	t.False(IsInteractive(t.terminal, writer))
	t.False(IsInteractive(reader, t.terminal))
}
